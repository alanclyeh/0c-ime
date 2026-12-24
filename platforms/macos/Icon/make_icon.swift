// 產生選單列的輸入法圖示（範本圖：只有黑與透明，系統依選單列深淺自動上色）。
// 用法：swift make_icon.swift <輸出.tiff> [預覽.png]
// 比照系統輸入法圖示的橫向圓角方塊（22×16 pt，含 1x 與 2x）：左邊鏤空「倉」，右邊鏤空「0c」。
import AppKit

// 「倉」用自有筆畫：直接用字型縮到這個大小，相鄰的橫畫會糊在一起。座標以左上角為原點，單位 pt。
struct CangStrokes {
    let roof: (left: CGPoint, top: CGPoint, right: CGPoint)
    let bar: (y: CGFloat, left: CGFloat, right: CGFloat)?
    let box: (left: CGFloat, right: CGFloat, rows: [CGFloat])
    let sweepEnd: CGPoint
    let mouth: CGRect

    // 直橫畫的邊緣都落在 0.5 pt 的格線上，2x 時剛好對齊像素。
    static let retina = CangStrokes(
        roof: (CGPoint(x: 1.6, y: 6.3), CGPoint(x: 7, y: 1.9), CGPoint(x: 12.4, y: 6.3)),
        bar: (5, 5, 9), box: (4, 10, [6.5, 8, 9.5]), sweepEnd: CGPoint(x: 2.1, y: 14),
        mouth: CGRect(x: 5.5, y: 11, width: 5, height: 2.5))
    // 1x 每一筆占滿一整個像素；高度放不下全部橫畫，省略「人」下面的短橫。
    static let standard = CangStrokes(
        roof: (CGPoint(x: 1.4, y: 5), CGPoint(x: 6.5, y: 1.6), CGPoint(x: 11.6, y: 5)),
        bar: nil, box: (3.5, 9.5, [5.5, 7.5, 9.5]), sweepEnd: CGPoint(x: 2, y: 14),
        mouth: CGRect(x: 5.5, y: 11.5, width: 4, height: 2))
}

func strokeCang(_ g: CGContext, _ c: CangStrokes, height: CGFloat) {
    g.saveGState()
    g.translateBy(x: 0, y: height)
    g.scaleBy(x: 1, y: -1)
    g.setStrokeColor(CGColor(gray: 0, alpha: 1))
    let bend = c.roof.top.y + 2.7
    g.setLineWidth(1.15)
    g.move(to: c.roof.left)
    g.addQuadCurve(to: c.roof.top, control: CGPoint(x: c.roof.top.x - 1.8, y: bend))
    g.addQuadCurve(to: c.roof.right, control: CGPoint(x: c.roof.top.x + 1.8, y: bend))
    g.strokePath()
    g.setLineWidth(1)
    if let bar = c.bar {
        g.addLines(between: [CGPoint(x: bar.left, y: bar.y), CGPoint(x: bar.right, y: bar.y)])
    }
    let top = c.box.rows[0], bottom = c.box.rows[2]
    for y in c.box.rows {
        g.addLines(between: [CGPoint(x: c.box.left, y: y), CGPoint(x: c.box.right + 0.5, y: y)])
    }
    g.addLines(between: [CGPoint(x: c.box.right, y: top), CGPoint(x: c.box.right, y: bottom)])
    g.move(to: CGPoint(x: c.box.left, y: top - 0.5))
    g.addLine(to: CGPoint(x: c.box.left, y: bottom))
    g.addQuadCurve(to: c.sweepEnd, control: CGPoint(x: c.box.left, y: bottom + 2.7))
    g.addRect(c.mouth)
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
    strokeCang(ctx.cgContext, scale == 1 ? .standard : .retina, height: h)
    let mark = NSAttributedString(string: "0c", attributes: [
        .font: NSFont.systemFont(ofSize: 6.2, weight: .heavy), .foregroundColor: NSColor.black, .kern: -0.2])
    let k = mark.size()
    mark.draw(at: NSPoint(x: w - 1.6 - k.width, y: 2.8))
    NSGraphicsContext.restoreGraphicsState()
    return rep
}

let args = CommandLine.arguments
let reps = [draw(scale: 1), draw(scale: 2)]
let image = NSImage(size: NSSize(width: 22, height: 16))
reps.forEach { image.addRepresentation($0) }
try! image.tiffRepresentation(using: .lzw, factor: 0)!.write(to: URL(fileURLWithPath: args[1]))
if args.count > 2 {
    // 預覽：放大 16 倍，左邊白底黑圖、右邊深底白圖（模擬淺色與深色選單列）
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
