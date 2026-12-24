// 產生選單列的輸入法圖示（範本圖：只有黑與透明，系統依選單列深淺自動上色）。
// 用法：swift make_icon.swift <輸出.tiff> [預覽.png]
// 比照系統輸入法圖示的橫向圓角方塊（22×16 pt，含 1x 與 2x）：左邊鏤空「倉」，右邊鏤空「0cj」。
import AppKit

// 「倉 0cj」用自有筆畫：直接用字型縮到這個大小，相鄰的筆畫會糊在一起。座標以左上角為原點，單位 pt。
struct IconStrokes {
    let roof: (left: CGPoint, top: CGPoint, right: CGPoint)
    let bar: (y: CGFloat, left: CGFloat, right: CGFloat)?
    let box: (left: CGFloat, right: CGFloat, rows: [CGFloat])
    let sweepEnd: CGPoint
    let mouth: CGRect
    let zero: CGRect
    let c: CGRect
    let j: (x: CGFloat, top: CGFloat, bottom: CGFloat, hook: CGFloat, dot: CGFloat)
    let corner: CGFloat  // 「0cj」的圓角半徑

    // 直橫畫的邊緣都落在 0.5 pt 的格線上，2x 時剛好對齊像素。
    static let retina = IconStrokes(
        roof: (CGPoint(x: 1.6, y: 6.3), CGPoint(x: 7, y: 1.9), CGPoint(x: 12.4, y: 6.3)),
        bar: (5, 5, 9), box: (4, 10, [6.5, 8, 9.5]), sweepEnd: CGPoint(x: 2.1, y: 14),
        mouth: CGRect(x: 5.5, y: 11, width: 4.5, height: 2.5),
        zero: CGRect(x: 12, y: 8, width: 2, height: 4), c: CGRect(x: 16, y: 9.5, width: 2, height: 2.5),
        j: (19.5, 9, 13.5, 18, 7.5), corner: 1)
    // 1x 每一筆占滿一整個像素；高度放不下全部橫畫，省略「人」下面的短橫。
    static let standard = IconStrokes(
        roof: (CGPoint(x: 1.4, y: 5), CGPoint(x: 6.5, y: 1.6), CGPoint(x: 11.6, y: 5)),
        bar: nil, box: (3.5, 9.5, [5.5, 7.5, 9.5]), sweepEnd: CGPoint(x: 2, y: 14),
        mouth: CGRect(x: 5.5, y: 11.5, width: 4, height: 2),
        zero: CGRect(x: 11.5, y: 7.5, width: 2, height: 4), c: CGRect(x: 15.5, y: 9.5, width: 2.5, height: 2),
        j: (19.5, 9, 13.5, 18, 7.5), corner: 0.5)
}

func strokeIcon(_ g: CGContext, _ s: IconStrokes, height: CGFloat) {
    g.saveGState()
    g.translateBy(x: 0, y: height)
    g.scaleBy(x: 1, y: -1)
    g.setStrokeColor(CGColor(gray: 0, alpha: 1))
    let bend = s.roof.top.y + 2.7
    g.setLineWidth(1.15)
    g.move(to: s.roof.left)
    g.addQuadCurve(to: s.roof.top, control: CGPoint(x: s.roof.top.x - 1.8, y: bend))
    g.addQuadCurve(to: s.roof.right, control: CGPoint(x: s.roof.top.x + 1.8, y: bend))
    g.strokePath()
    g.setLineWidth(1)
    if let bar = s.bar {
        g.addLines(between: [CGPoint(x: bar.left, y: bar.y), CGPoint(x: bar.right, y: bar.y)])
    }
    let top = s.box.rows[0], bottom = s.box.rows[2]
    for y in s.box.rows {
        g.addLines(between: [CGPoint(x: s.box.left, y: y), CGPoint(x: s.box.right + 0.5, y: y)])
    }
    g.addLines(between: [CGPoint(x: s.box.right, y: top), CGPoint(x: s.box.right, y: bottom)])
    g.move(to: CGPoint(x: s.box.left, y: top - 0.5))
    g.addLine(to: CGPoint(x: s.box.left, y: bottom))
    g.addQuadCurve(to: s.sweepEnd, control: CGPoint(x: s.box.left, y: bottom + 2.7))
    g.addRect(s.mouth)
    g.addPath(CGPath(roundedRect: s.zero, cornerWidth: s.corner, cornerHeight: s.corner, transform: nil))
    let c = s.c
    g.move(to: CGPoint(x: c.maxX, y: c.minY))
    g.addArc(tangent1End: CGPoint(x: c.minX, y: c.minY), tangent2End: CGPoint(x: c.minX, y: c.maxY), radius: s.corner)
    g.addArc(tangent1End: CGPoint(x: c.minX, y: c.maxY), tangent2End: CGPoint(x: c.maxX, y: c.maxY), radius: s.corner)
    g.addLine(to: CGPoint(x: c.maxX, y: c.maxY))
    g.move(to: CGPoint(x: s.j.x, y: s.j.top))
    g.addArc(tangent1End: CGPoint(x: s.j.x, y: s.j.bottom), tangent2End: CGPoint(x: s.j.hook, y: s.j.bottom), radius: s.corner)
    g.addLine(to: CGPoint(x: s.j.hook, y: s.j.bottom))
    g.addLines(between: [CGPoint(x: s.j.x - 0.5, y: s.j.dot), CGPoint(x: s.j.x + 0.5, y: s.j.dot)])
    g.strokePath()
    g.restoreGState()
}

func draw(scale: CGFloat) -> NSBitmapImageRep {
    let w: CGFloat = 22, h: CGFloat = 16
    let rep = NSBitmapImageRep(bitmapDataPlanes: nil, pixelsWide: Int(w * scale), pixelsHigh: Int(h * scale), bitsPerSample: 8,
                               samplesPerPixel: 4, hasAlpha: true, isPlanar: false,
                               colorSpaceName: .deviceRGB, bytesPerRow: 0, bitsPerPixel: 0)!
    rep.size = NSSize(width: w, height: h)
    NSGraphicsContext.saveGraphicsState()
    let ctx = NSGraphicsContext(bitmapImageRep: rep)!
    NSGraphicsContext.current = ctx
    NSColor.black.setFill()
    NSBezierPath(roundedRect: NSRect(x: 0.5, y: 0.5, width: w - 1, height: h - 1), xRadius: 3.5, yRadius: 3.5).fill()
    ctx.compositingOperation = .destinationOut
    strokeIcon(ctx.cgContext, scale == 1 ? .standard : .retina, height: h)
    NSGraphicsContext.restoreGraphicsState()
    return rep
}

let args = CommandLine.arguments
let reps = [draw(scale: 1), draw(scale: 2)]
let image = NSImage(size: NSSize(width: 22, height: 16))
reps.forEach { image.addRepresentation($0) }
try! image.tiffRepresentation(using: .lzw, factor: 0)!.write(to: URL(fileURLWithPath: args[1]))
if args.count > 2 {
    // 預覽：放大 16 倍，左邊白底黑圖、右邊深底白圖（模擬淺色與深色選單列）。
    // 只畫 2x 的筆畫；改 1x 的筆畫時，要直接放大 tiff 裡 22×16 那張來看。
    let W: CGFloat = 352, H: CGFloat = 256
    let big = NSImage(size: NSSize(width: W, height: H))
    big.addRepresentation(draw(scale: 16))
    let out = NSImage(size: NSSize(width: W * 2, height: H))
    out.lockFocus()
    NSColor.white.setFill(); NSRect(x: 0, y: 0, width: W, height: H).fill()
    NSColor(white: 0.12, alpha: 1).setFill(); NSRect(x: W, y: 0, width: W, height: H).fill()
    big.draw(in: NSRect(x: 0, y: 0, width: W, height: H))
    let tinted = NSImage(size: NSSize(width: W, height: H))
    tinted.lockFocus()
    big.draw(in: NSRect(x: 0, y: 0, width: W, height: H))
    NSColor.white.set(); NSRect(x: 0, y: 0, width: W, height: H).fill(using: .sourceAtop)
    tinted.unlockFocus()
    tinted.draw(in: NSRect(x: W, y: 0, width: W, height: H))
    out.unlockFocus()
    let rep = NSBitmapImageRep(data: out.tiffRepresentation!)!
    try! rep.representation(using: .png, properties: [:])!.write(to: URL(fileURLWithPath: args[2]))
}
