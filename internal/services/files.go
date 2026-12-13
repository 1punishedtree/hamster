package services

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/15b883/hamster/internal/dsm"
	"github.com/15b883/hamster/internal/i18n"
	"github.com/wailsapp/wails/v3/pkg/application"
)

// FileItem is one row in the file list.
type FileItem struct {
	Name        string `json:"name"`
	Path        string `json:"path"`
	IsDir       bool   `json:"isdir"`
	Size        *int64 `json:"size"`
	ModifiedAt  *int64 `json:"modifiedAt"`
	StoragePool string `json:"storagePool"`
}

// Transfer is the payload emitted on "hamster:transfer".
// Kind is "upload" or "download" for a file transfer. Other work (rename,
// delete, move, new folder) leaves it empty so the shelf can ignore it.
type Transfer struct {
	Active      bool    `json:"active"`
	Kind        string  `json:"kind,omitempty"`
	Message     string  `json:"message"`
	FileName    string  `json:"fileName"`
	Determinate bool    `json:"determinate"`
	Progress    float64 `json:"progress"`
	Paused      bool    `json:"paused"`
	Seq         uint64  `json:"seq"`
}

// Files is the 文件 plugin.
type Files struct {
	core *Core
	xfer xferSlot
}

func NewFiles(core *Core) *Files { return &Files{core: core} }

func (f *Files) ServiceName() string { return "Files" }

// List returns shares at "/" and folder children everywhere else.
func (f *Files) List(ctx context.Context, folder string) ([]FileItem, error) {
	client, sid, err := f.core.API()
	if err != nil {
		return nil, err
	}
	var files []dsm.File
	if folder == "" || folder == "/" {
		files, err = client.ListFileShares(ctx, sid, 0, 200)
	} else {
		files, err = client.ListFolder(ctx, sid, folder, 0, 200)
	}
	if err != nil {
		return nil, explain(err, i18n.T("加载失败", "Load failed"))
	}
	storageInfo := dsm.StorageInfo{}
	for _, file := range files {
		if file.Additional != nil && strings.TrimSpace(file.Additional.RealPath) != "" {
			// Storage metadata is supplementary; if DSM cannot provide it, keep the
			// directory listing usable and render the pool as unknown.
			storageInfo, _ = client.LoadStorage(ctx, sid)
			break
		}
	}

	items := make([]FileItem, 0, len(files))
	for _, file := range files {
		item := FileItem{Name: file.Name, Path: file.Path, IsDir: file.IsDir}
		if file.Additional != nil {
			item.Size = file.Additional.Size
			item.StoragePool = storagePoolForPath(file.Additional.RealPath, storageInfo)
			if file.Additional.Time != nil {
				item.ModifiedAt = file.Additional.Time.MTime
			}
		}
		items = append(items, item)
	}
	return items, nil
}

// storagePoolForPath resolves a File Station real_path through the DSM volume
// metadata. Unrecognized pool_path formats intentionally stay unmapped.
func storagePoolForPath(realPath string, info dsm.StorageInfo) string {
	realPath = cleanDSMPath(realPath)
	if realPath == "" {
		return ""
	}

	volumeIndex := -1
	longestVolumePath := 0
	for i, volume := range info.Volumes {
		volumePath := cleanDSMPath(volume.VolPath)
		if volumePath == "" || volumePath == "/" || !pathIsWithin(realPath, volumePath) {
			continue
		}
		if len(volumePath) > longestVolumePath {
			volumeIndex = i
			longestVolumePath = len(volumePath)
		}
	}
	if volumeIndex < 0 {
		return ""
	}

	volume := info.Volumes[volumeIndex]
	for i, pool := range info.StoragePools {
		if poolPathMatches(volume.PoolPath, pool.ID) {
			return storagePoolName(pool, i)
		}
	}
	if len(info.StoragePools) == 1 {
		return storagePoolName(info.StoragePools[0], 0)
	}
	return ""
}

func cleanDSMPath(value string) string {
	value = strings.TrimSpace(value)
	if value == "" || !strings.HasPrefix(value, "/") {
		return ""
	}
	return path.Clean(value)
}

func pathIsWithin(candidate, root string) bool {
	return candidate == root || strings.HasPrefix(candidate, strings.TrimSuffix(root, "/")+"/")
}

func poolPathMatches(poolPath, poolID string) bool {
	poolPath = strings.ToLower(strings.TrimSpace(poolPath))
	poolID = strings.ToLower(strings.TrimSpace(poolID))
	if poolPath == "" || poolID == "" {
		return false
	}
	base := path.Base(poolPath)
	if base == poolID {
		return true
	}
	for _, prefix := range []string{"pool_", "pool-", "storage_pool_", "storage-pool-"} {
		if strings.TrimPrefix(base, prefix) == poolID {
			return true
		}
	}
	return false
}

const maxPreviewImageBytes = 25 * 1024 * 1024

var previewImageMIMEs = map[string]string{
	".apng": "image/apng",
	".avif": "image/avif",
	".bmp":  "image/bmp",
	".gif":  "image/gif",
	".heic": "image/heic",
	".heif": "image/heif",
	".jpeg": "image/jpeg",
	".jpg":  "image/jpeg",
	".png":  "image/png",
	".tif":  "image/tiff",
	".tiff": "image/tiff",
	".webp": "image/webp",
}

var previewVideoMIMEs = map[string]string{
	".3g2":  "video/3gpp2",
	".3gp":  "video/3gpp",
	".avi":  "video/x-msvideo",
	".flv":  "video/x-flv",
	".m2ts": "video/mp2t",
	".m4v":  "video/x-m4v",
	".mkv":  "video/x-matroska",
	".mov":  "video/quicktime",
	".mp4":  "video/mp4",
	".mpeg": "video/mpeg",
	".mpg":  "video/mpeg",
	".mts":  "video/mp2t",
	".ogv":  "video/ogg",
	".ts":   "video/mp2t",
	".webm": "video/webm",
	".wmv":  "video/x-ms-wmv",
}

// VideoPreviewURL returns an opaque local URL. Video bytes are streamed by the
// Wails asset handler so large videos do not have to cross the bridge as base64.
func (f *Files) VideoPreviewURL(_ context.Context, filePath string) (string, error) {
	if filePath == "" || !strings.HasPrefix(filePath, "/") || strings.ContainsRune(filePath, '\x00') {
		return "", errors.New(i18n.T("视频路径无效", "Invalid video path"))
	}
	contentType, ok := previewVideoMIMEs[strings.ToLower(filepath.Ext(filePath))]
	if !ok {
		return "", errors.New(i18n.T("暂不支持预览该视频格式", "This video format cannot be previewed yet"))
	}
	if _, _, err := f.core.API(); err != nil {
		return "", err
	}
	if f.core.media == nil {
		return "", errors.New(i18n.T("视频预览不可用", "Video preview is unavailable"))
	}
	return f.core.media.register(filePath, contentType)
}

// PreviewImage returns a data URL for supported raster images, capped to keep
// the desktop bridge from loading unbounded files into memory. SVG is excluded.
func (f *Files) PreviewImage(ctx context.Context, path string) (string, error) {
	if path == "" || !strings.HasPrefix(path, "/") {
		return "", errors.New(i18n.T("图片路径无效", "Invalid image path"))
	}
	imageMIME, ok := previewImageMIMEs[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return "", errors.New(i18n.T("暂不支持预览该图片格式", "This image format cannot be previewed yet"))
	}
	client, sid, err := f.core.API()
	if err != nil {
		return "", err
	}
	rawURL, err := client.DownloadURL(sid, []string{path})
	if err != nil {
		return "", explain(err, i18n.T("图片加载失败", "Could not load the image"))
	}
	data, err := client.DownloadBytes(ctx, rawURL, maxPreviewImageBytes)
	if errors.Is(err, dsm.ErrDownloadTooLarge) {
		return "", errors.New(i18n.T("图片超过 25 MB，暂不支持预览，请先下载", "The image is over 25 MB and cannot be previewed. Download it first."))
	}
	if err != nil {
		return "", explain(err, i18n.T("图片加载失败", "Could not load the image"))
	}
	if len(data) == 0 {
		return "", errors.New(i18n.T("图片内容为空", "The image is empty"))
	}
	return "data:" + imageMIME + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

const (
	maxThumbnailSourceBytes = 10 * 1024 * 1024
	thumbnailRequestTimeout = 30 * time.Second
)

// Thumbnail returns a bounded source image for grid view. The frontend downsizes
// it before caching so the gallery stays responsive without relying on DSM's
// version-specific Thumb endpoint.
func (f *Files) Thumbnail(ctx context.Context, path string) (string, error) {
	if path == "" || !strings.HasPrefix(path, "/") {
		return "", errors.New(i18n.T("图片路径无效", "Invalid image path"))
	}
	fallbackMIME, ok := previewImageMIMEs[strings.ToLower(filepath.Ext(path))]
	if !ok {
		return "", errors.New(i18n.T("暂不支持该图片格式", "This image format is not supported yet"))
	}
	client, sid, err := f.core.API()
	if err != nil {
		return "", err
	}
	rawURL, err := client.DownloadURL(sid, []string{path})
	if err != nil {
		return "", explain(err, i18n.T("读取图片失败", "Could not read the image"))
	}
	thumbnailCtx, cancel := context.WithTimeout(ctx, thumbnailRequestTimeout)
	defer cancel()
	data, err := client.DownloadBytes(thumbnailCtx, rawURL, maxThumbnailSourceBytes)
	if errors.Is(err, context.DeadlineExceeded) {
		return "", errors.New(i18n.T("读取图片超时", "Reading the image timed out"))
	}
	if errors.Is(err, dsm.ErrDownloadTooLarge) {
		return "", errors.New(i18n.T("图片超过 10 MB，未加载缩略图", "The image is over 10 MB, so no thumbnail was loaded"))
	}
	if err != nil {
		return "", explain(err, i18n.T("读取图片失败", "Could not read the image"))
	}
	if len(data) == 0 {
		return "", errors.New(i18n.T("图片内容为空", "The image is empty"))
	}
	imageMIME := http.DetectContentType(data)
	if !strings.HasPrefix(imageMIME, "image/") || imageMIME == "image/svg+xml" {
		imageMIME = fallbackMIME
	}
	return "data:" + imageMIME + ";base64," + base64.StdEncoding.EncodeToString(data), nil
}

// Upload asks for local files and sends them into dest. "/" is rejected.
// Cancelling the dialog returns no error.
func (f *Files) Upload(ctx context.Context, dest string) error {
	return f.uploadPicked(ctx, dest, "files")
}

// UploadFolder asks for local folders and uploads each one into dest, keeping
// its name and everything inside it. Cancelling the dialog returns no error.
func (f *Files) UploadFolder(ctx context.Context, dest string) error {
	return f.uploadPicked(ctx, dest, "folders")
}

func (f *Files) uploadPicked(ctx context.Context, dest, kind string) error {
	if dest == "" || dest == "/" {
		return errors.New(i18n.T("请先进入具体目录再上传", "Open a folder before uploading"))
	}
	picked, err := pickUploadKind(kind)
	if err != nil {
		if kind == "folders" {
			return errors.New(i18n.T("选择文件夹失败", "Could not choose a folder"))
		}
		return errors.New(i18n.T("选择文件失败", "Could not choose files"))
	}
	if len(picked) == 0 {
		return nil
	}
	return f.UploadPaths(ctx, picked, dest)
}

// UploadPaths uploads dropped local files and folders into the currently open
// folder. A folder is recreated under dest with the same relative layout.
// Empty directories are created explicitly, because the upload API only sends files.
func (f *Files) UploadPaths(ctx context.Context, paths []string, dest string) error {
	if dest == "" || dest == "/" {
		return errors.New(i18n.T("请先进入具体目录再上传", "Open a folder before uploading"))
	}
	if len(paths) == 0 {
		return nil
	}
	plan, err := planUploads(paths, dest)
	if err != nil {
		if errors.Is(err, errNotFileOrFolder) {
			return errors.New(i18n.T("上传失败：只能上传文件或文件夹", "Upload failed: only files or folders can be uploaded"))
		}
		return errors.New(i18n.T("上传失败", "Upload failed"))
	}
	total := len(plan.files) + len(plan.dirs)
	if total == 0 {
		return nil
	}
	client, sid, err := f.core.API()
	if err != nil {
		return err
	}
	gate := f.startGate()
	defer func() {
		f.emitTransfer(Transfer{})
		f.stopGate()
	}()
	done := 0
	report := func(name string, within float64) {
		if within < 0 {
			within = 0
		} else if within > 1 {
			within = 1
		}
		f.emitTransfer(Transfer{
			Active:      true,
			Kind:        "upload",
			Message:     i18n.T("上传中…", "Uploading…"),
			FileName:    name,
			Determinate: true,
			Progress:    (float64(done) + within) / float64(total),
		})
	}
	for _, dir := range plan.dirs {
		if err := ctx.Err(); err != nil {
			return err
		}
		report(dir.display, 0)
		err := client.CreateFolder(ctx, sid, dir.parent, dir.name, true)
		if err != nil && !alreadyExists(err) {
			return explain(err, i18n.T("上传失败", "Upload failed"))
		}
		report(dir.display, 1)
		done++
	}
	for _, file := range plan.files {
		if err := ctx.Err(); err != nil {
			return err
		}
		report(file.display, 0)
		env, err := client.UploadFile(ctx, sid, file.local, file.dest, true, true, func(value float64) {
			report(file.display, value)
		}, gate)
		if err != nil {
			return explainUpload(err)
		}
		if !env.Success {
			return errors.New(i18n.T("上传失败（code=", "Upload failed (code=") + itoa(env.Code()) + i18n.T("）", ")"))
		}
		done++
	}
	return nil
}

// explainUpload keeps a cause the shelf can show. The raw error is not used:
// an HTTP failure includes the request URL, and that URL carries the session id.
func explainUpload(err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return err
	}
	var op *dsm.OpError
	if errors.As(err, &op) {
		return errors.New(op.Message)
	}
	var httpErr *dsm.HTTPError
	if errors.As(err, &httpErr) {
		return errors.New(httpErr.Error())
	}
	if errors.Is(err, syscall.ENOSPC) {
		return errors.New(i18n.T("上传失败：磁盘空间不足", "Upload failed: not enough disk space"))
	}
	if errors.Is(err, os.ErrPermission) {
		return errors.New(i18n.T("上传失败：没有读取这个文件的权限", "Upload failed: this file cannot be read"))
	}
	if errors.Is(err, os.ErrNotExist) {
		return errors.New(i18n.T("上传失败：找不到这个文件", "Upload failed: this file cannot be found"))
	}
	if errors.Is(err, context.DeadlineExceeded) {
		return errors.New(i18n.T("上传失败：超时", "Upload failed: timed out"))
	}
	if errors.Is(err, dsm.ErrInvalidJSON) {
		return errors.New(i18n.T("上传失败：群晖返回的内容无法识别", "Upload failed: the NAS returned an unreadable response"))
	}
	var netErr net.Error
	if errors.As(err, &netErr) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		if netErr != nil && netErr.Timeout() {
			return errors.New(i18n.T("上传失败：超时", "Upload failed: timed out"))
		}
		return errors.New(i18n.T("上传失败：网络中断", "Upload failed: the connection dropped"))
	}
	return errors.New(i18n.T("上传失败", "Upload failed"))
}

// CreateFolder makes one folder inside parent. "/" is rejected: that view is
// the share list, and a share is not created here.
func (f *Files) CreateFolder(ctx context.Context, parent, name string) error {
	parent = path.Clean(strings.TrimSpace(parent))
	name = strings.TrimSpace(name)
	if parent == "/" || parent == "." || !strings.HasPrefix(parent, "/") || strings.ContainsRune(parent, 0) {
		return errors.New(i18n.T("请先进入具体目录再新建文件夹", "Open a folder before creating one"))
	}
	if !validFolderName(name) {
		return errors.New(i18n.T("文件夹名称无效", "Invalid folder name"))
	}
	client, sid, err := f.core.API()
	if err != nil {
		return err
	}
	emit(Transfer{Active: true, Message: i18n.T("新建文件夹中…", "Creating folder…")})
	err = client.CreateFolder(ctx, sid, parent, name, false)
	emit(Transfer{})
	if err != nil {
		return explain(err, i18n.T("新建文件夹失败", "Could not create the folder"))
	}
	return nil
}

// Download saves every selected path into the user's Downloads folder, one at
// a time. Files keep their original name and format. A selected folder comes
// back from DSM as a zip and is extracted to ~/Downloads/<folder name>.
// The returned string is the full path of the last item saved.
func (f *Files) Download(ctx context.Context, paths []string) (string, error) {
	client, sid, err := f.core.API()
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", errors.New(i18n.T("下载失败", "Download failed"))
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", errors.New(i18n.T("下载失败", "Download failed"))
	}
	dir := filepath.Join(home, "Downloads")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", errors.New(i18n.T("下载失败", "Download failed"))
	}
	gate := f.startGate()
	defer func() {
		f.emitTransfer(Transfer{})
		f.stopGate()
	}()

	total := len(paths)
	one := func(i int, p string) (string, error) {
		rawURL, err := client.DownloadURL(sid, []string{p})
		if err != nil {
			return "", explain(err, i18n.T("下载失败", "Download failed"))
		}
		message := i18n.T("下载中…", "Downloading…")
		if total > 1 {
			message = fmt.Sprintf(i18n.T("下载中 %d/%d…", "Downloading %d/%d…"), i+1, total)
		}
		fileName := filepath.Base(strings.TrimRight(p, "/"))
		report := func(value float64) {
			f.emitTransfer(Transfer{Active: true, Kind: "download", Message: message, FileName: fileName, Determinate: true, Progress: (float64(i) + value) / float64(total)})
		}
		report(0)
		tempPath, filename, err := client.Download(ctx, rawURL, report, gate)
		if err != nil {
			return "", explain(err, i18n.T("下载失败", "Download failed"))
		}
		defer os.Remove(tempPath)

		original := filepath.Base(strings.TrimRight(p, "/"))
		if isFolderZip(original, filename, tempPath) {
			dest, err := extractZip(tempPath, dir, original)
			if err != nil {
				return "", errors.New(i18n.T("解压失败", "Could not extract the archive"))
			}
			return dest, nil
		}

		filename = resolveDownloadName(filename, []string{p})
		dest := uniquePath(dir, filename)
		if err := moveFile(tempPath, dest); err != nil {
			return "", errors.New(i18n.T("下载失败", "Download failed"))
		}
		return dest, nil
	}

	var last string
	for i, p := range paths {
		saved, err := one(i, p)
		if err != nil {
			return "", err
		}
		last = saved
	}
	return last, nil
}

// FolderSize returns the total size in bytes of one folder. DSM's list API
// leaves folder sizes empty, so the UI asks for them one folder at a time.
// Cancelling ctx stops the DSM task.
func (f *Files) FolderSize(ctx context.Context, folder string) (int64, error) {
	if folder == "" || !strings.HasPrefix(folder, "/") || strings.ContainsRune(folder, '\x00') {
		return 0, errors.New(i18n.T("文件夹路径无效", "Invalid folder path"))
	}
	client, sid, err := f.core.API()
	if err != nil {
		return 0, err
	}
	size, err := client.DirSize(ctx, sid, folder)
	if err != nil {
		return 0, explain(err, i18n.T("计算大小失败", "Could not calculate the size"))
	}
	return size, nil
}

// Rename changes one path's final component.
func (f *Files) Rename(ctx context.Context, path, name string) error {
	client, sid, err := f.core.API()
	if err != nil {
		return err
	}
	emit(Transfer{Active: true, Message: i18n.T("重命名中…", "Renaming…")})
	err = client.RenameFile(ctx, sid, path, name)
	emit(Transfer{})
	if err != nil {
		return explain(err, i18n.T("重命名失败", "Rename failed"))
	}
	return nil
}

// protectedShares can never be deleted or moved: they are the user's core
// home shares, and touching them would be destructive and hard to recover from.
var protectedShares = map[string]bool{"/home": true, "/homes": true}

func isProtectedPath(p string) bool {
	return protectedShares[path.Clean(strings.TrimSpace(p))]
}

// Delete permanently removes every selected path.
func (f *Files) Delete(ctx context.Context, paths []string) error {
	if len(paths) == 0 {
		return errors.New(i18n.T("删除失败", "Delete failed"))
	}
	for _, p := range paths {
		if isProtectedPath(p) {
			return errors.New(i18n.T("home 和 homes 不允许删除", "home and homes cannot be deleted"))
		}
	}
	client, sid, err := f.core.API()
	if err != nil {
		return err
	}
	emit(Transfer{Active: true, Message: i18n.T("删除中…", "Deleting…")})
	err = client.DeleteFiles(ctx, sid, paths)
	emit(Transfer{})
	if err != nil {
		return explain(err, i18n.T("删除失败", "Delete failed"))
	}
	return nil
}

// Move relocates every selected path into destFolder.
func (f *Files) Move(ctx context.Context, paths []string, destFolder string) error {
	if len(paths) == 0 || destFolder == "" || !strings.HasPrefix(destFolder, "/") {
		return errors.New(i18n.T("移动失败", "Move failed"))
	}
	for _, p := range paths {
		if isProtectedPath(p) {
			return errors.New(i18n.T("home 和 homes 不允许移动", "home and homes cannot be moved"))
		}
	}
	client, sid, err := f.core.API()
	if err != nil {
		return err
	}
	emit(Transfer{Active: true, Message: i18n.T("移动中…", "Moving…")})
	err = client.MoveFiles(ctx, sid, paths, destFolder)
	emit(Transfer{})
	if err != nil {
		return explain(err, i18n.T("移动失败", "Move failed"))
	}
	return nil
}

// pickUploadKind opens a file dialog or a folder dialog. "folders" selects
// directories only, so opening one chooses it instead of stepping inside.
// Anything else selects files. Several items can be chosen at once.
// Cancelling returns no paths and no error.
func pickUploadKind(kind string) ([]string, error) {
	app := application.Get()
	if app == nil || app.Dialog == nil {
		return nil, errors.New("dialog unavailable")
	}
	files, dirs := true, false
	title := i18n.T("选择文件", "Choose files")
	if kind == "folders" {
		files, dirs = false, true
		title = i18n.T("选择文件夹", "Choose a folder")
	}
	paths, err := app.Dialog.OpenFile().
		SetTitle(title).
		CanChooseFiles(files).
		CanChooseDirectories(dirs).
		PromptForMultipleSelection()
	if err != nil {
		return nil, err
	}
	picked := make([]string, 0, len(paths))
	for _, item := range paths {
		if strings.TrimSpace(item) != "" {
			picked = append(picked, item)
		}
	}
	return picked, nil
}

func emit(event Transfer) {
	app := application.Get()
	if app == nil || app.Event == nil {
		return
	}
	app.Event.Emit("hamster:transfer", event)
}

func itoa(value int) string {
	return fmt.Sprintf("%d", value)
}

// resolveDownloadName keeps the original file name (and extension) when a single
// file is downloaded but DSM's Content-Disposition is missing or has no extension.
func resolveDownloadName(name string, paths []string) string {
	if len(paths) != 1 {
		return name
	}
	original := filepath.Base(strings.TrimRight(paths[0], "/"))
	if original == "" || original == "." || original == string(filepath.Separator) {
		return name
	}
	if name == "download" || (filepath.Ext(name) == "" && filepath.Ext(original) != "") {
		return original
	}
	return name
}

func uniquePath(dir, name string) string {
	base := filepath.Base(name)
	if base == "" || base == "." || base == string(filepath.Separator) {
		base = "download"
	}
	candidate := filepath.Join(dir, base)
	if _, err := os.Stat(candidate); errors.Is(err, os.ErrNotExist) {
		return candidate
	}
	ext := filepath.Ext(base)
	stem := strings.TrimSuffix(base, ext)
	for i := 1; i < 1000; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s (%d)%s", stem, i, ext))
		if _, err := os.Stat(next); errors.Is(err, os.ErrNotExist) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d%s", stem, time.Now().Unix(), ext))
}

func moveFile(src, dest string) error {
	if err := os.Rename(src, dest); err == nil {
		return nil
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dest)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		_ = os.Remove(dest)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(dest)
		return closeErr
	}
	return os.Remove(src)
}
