import Foundation
import CoreGraphics
import ImageIO
import UniformTypeIdentifiers

// Regenerate the Hamster icon from the source PNG:
//  1. crop away the large white frame around the rounded-square artwork
//  2. make the remaining white (the frame corners and negative space) transparent
//  3. draw it centered on a 1024x1024 transparent canvas with ~10% padding
// Outputs a clean transparent icon that macOS renders as a rounded square.

let srcPath = CommandLine.arguments.count > 1
    ? CommandLine.arguments[1]
    : "/Users/15b883/Pictures/极简黑白松鼠应用图标.png"
let outPaths = CommandLine.arguments.count > 2
    ? Array(CommandLine.arguments.dropFirst(2))
    : [
        "/Users/15b883/github/hamster/assets/hamster-icon.png",
        "/Users/15b883/github/hamster/internal/gui/assets/app-icon.png",
    ]

guard let source = CGImageSourceCreateImageAtIndex(
    CGImageSourceCreateWithURL(URL(fileURLWithPath: srcPath) as CFURL, nil)!, 0, nil
) else {
    print("cannot read \(srcPath)")
    exit(1)
}

let w = source.width
let h = source.height

// Decode the source to RGBA so we can inspect and edit alpha.
let cs = CGColorSpaceCreateDeviceRGB()
let ctx = CGContext(data: nil, width: w, height: h, bitsPerComponent: 8, bytesPerRow: w * 4,
                    space: cs, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
ctx.draw(source, in: CGRect(x: 0, y: 0, width: w, height: h))
let buf = ctx.data!.assumingMemoryBound(to: UInt8.self)

// Locate the rounded-square artwork: the light-gray backing sits around 243..250
// while the outer frame is near-white (252+). Use >251 as "frame white".
var minX = w, minY = h, maxX = -1, maxY = -1
for y in 0..<h {
    for x in 0..<w {
        let i = (y * w + x) * 4
        let r = Int(buf[i]), g = Int(buf[i + 1]), b = Int(buf[i + 2])
        if buf[i + 3] > 0 && (r <= 251 || g <= 251 || b <= 251) {
            if x < minX { minX = x }
            if x > maxX { maxX = x }
            if y < minY { minY = y }
            if y > maxY { maxY = y }
        }
    }
}
// Pad the crop by a couple of pixels so the rounded corners aren't clipped.
let cropX = max(0, minX - 2)
let cropY = max(0, minY - 2)
let cropW = min(w - cropX, maxX - minX + 5)
let cropH = min(h - cropY, maxY - minY + 5)
print("crop \(cropX),\(cropY) \(cropW)x\(cropH) from \(w)x\(h)")

guard let cropped = source.cropping(to: CGRect(x: cropX, y: cropY, width: cropW, height: cropH)) else {
    print("crop failed")
    exit(1)
}

// Draw the crop onto a 1024 canvas, then knock the near-white pixels transparent.
// Clip to a rounded-square mask as well: the source artwork has pale backing pixels
// near its corners, which otherwise survive as visible square edges in some contexts.
let size = 1024
let finalCtx = CGContext(data: nil, width: size, height: size, bitsPerComponent: 8, bytesPerRow: size * 4,
                         space: cs, bitmapInfo: CGImageAlphaInfo.premultipliedLast.rawValue)!
finalCtx.clear(CGRect(x: 0, y: 0, width: size, height: size))

let inset = CGFloat(size) * 0.06
let drawRect = CGRect(x: inset, y: inset, width: CGFloat(size) - inset * 2, height: CGFloat(size) - inset * 2)
let cornerRadius = drawRect.width * 0.22
let roundedMask = CGPath(roundedRect: drawRect, cornerWidth: cornerRadius, cornerHeight: cornerRadius, transform: nil)
finalCtx.addPath(roundedMask)
finalCtx.clip()
finalCtx.interpolationQuality = .high
finalCtx.draw(cropped, in: drawRect)

// Knock out only the near-white that touches the canvas edge (the frame outside
// the artwork). White strokes inside the drawing, such as the gap between the
// squirrel and the acorn, are enclosed by black and stay opaque.
let outBuf = finalCtx.data!.assumingMemoryBound(to: UInt8.self)
func clearable(_ p: Int) -> Bool {
    let i = p * 4
    if outBuf[i + 3] == 0 { return true }
    return Int(outBuf[i]) > 251 && Int(outBuf[i + 1]) > 251 && Int(outBuf[i + 2]) > 251
}
var seen = [Bool](repeating: false, count: size * size)
var stack: [Int] = []
for k in 0..<size {
    stack.append(k)
    stack.append((size - 1) * size + k)
    stack.append(k * size)
    stack.append(k * size + size - 1)
}
while let p = stack.popLast() {
    if seen[p] || !clearable(p) { continue }
    seen[p] = true
    let i = p * 4
    outBuf[i] = 0; outBuf[i + 1] = 0; outBuf[i + 2] = 0; outBuf[i + 3] = 0
    let x = p % size, y = p / size
    if x > 0 { stack.append(p - 1) }
    if x < size - 1 { stack.append(p + 1) }
    if y > 0 { stack.append(p - size) }
    if y < size - 1 { stack.append(p + size) }
}

guard let outImage = finalCtx.makeImage() else {
    print("makeImage failed")
    exit(1)
}

for path in outPaths {
    let url = URL(fileURLWithPath: path)
    guard let dest = CGImageDestinationCreateWithURL(url as CFURL, UTType.png.identifier as CFString, 1, nil) else {
        print("cannot create destination \(path)")
        exit(1)
    }
    CGImageDestinationAddImage(dest, outImage, nil)
    guard CGImageDestinationFinalize(dest) else {
        print("write failed \(path)")
        exit(1)
    }
    print("wrote \(path)")
}
