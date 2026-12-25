// Build tool only. Draw the same geometry at every Finder and Dock resolution.
import AppKit

let directory = URL(fileURLWithPath: CommandLine.arguments[1], isDirectory: true)
let ocean = NSColor(srgbRed: 0.06, green: 0.18, blue: 0.22, alpha: 1)
let lake = NSColor(srgbRed: 0.09, green: 0.43, blue: 0.43, alpha: 1)
let mint = NSColor(srgbRed: 0.78, green: 0.98, blue: 0.87, alpha: 1)
let gold = NSColor(srgbRed: 1.0, green: 0.72, blue: 0.37, alpha: 1)
for points in [16, 32, 128, 256, 512] {
    for scale in [1, 2] {
        let size = points * scale
        guard let bitmap = NSBitmapImageRep(
            bitmapDataPlanes: nil, pixelsWide: size, pixelsHigh: size, bitsPerSample: 8,
            samplesPerPixel: 4, hasAlpha: true, isPlanar: false, colorSpaceName: .deviceRGB,
            bytesPerRow: 0, bitsPerPixel: 0
        ), let context = NSGraphicsContext(bitmapImageRep: bitmap) else { exit(1) }
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current = context
        let ratio = CGFloat(size) / 1024
        context.cgContext.scaleBy(x: ratio, y: ratio)
        context.cgContext.clear(CGRect(x: 0, y: 0, width: 1024, height: 1024))
        let plate = NSBezierPath(roundedRect: NSRect(x: 86, y: 86, width: 852, height: 852),
                                 xRadius: 198, yRadius: 198)
        NSGradient(starting: lake, ending: ocean)?.draw(in: plate, angle: -60)
        let ring = NSBezierPath()
        ring.appendArc(withCenter: NSPoint(x: 512, y: 512), radius: 232,
                       startAngle: 72, endAngle: 360, clockwise: false)
        ring.lineWidth = 97
        ring.lineCapStyle = .round
        mint.setStroke()
        ring.stroke()
        gold.setFill()
        NSBezierPath(ovalIn: NSRect(x: 640, y: 586, width: 128, height: 128)).fill()
        NSGraphicsContext.restoreGraphicsState()
        let suffix = scale == 1 ? "" : "@2x"
        let name = "icon_\(points)x\(points)\(suffix).png"
        guard let png = bitmap.representation(using: .png, properties: [:]) else { exit(1) }
        try png.write(to: directory.appendingPathComponent(name))
    }
}
