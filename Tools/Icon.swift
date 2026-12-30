import AppKit

let folder = URL(fileURLWithPath:CommandLine.arguments[1])
try FileManager.default.createDirectory(at:folder,withIntermediateDirectories:true)
for size in [16,32,128,256,512] {
    for factor in [1,2] {
        let pixels = size*factor
        let bitmap=NSBitmapImageRep(bitmapDataPlanes:nil,pixelsWide:pixels,pixelsHigh:pixels,bitsPerSample:8,
            samplesPerPixel:4,hasAlpha:true,isPlanar:false,colorSpaceName:.deviceRGB,bytesPerRow:0,bitsPerPixel:0)!
        NSGraphicsContext.saveGraphicsState()
        NSGraphicsContext.current=NSGraphicsContext(bitmapImageRep:bitmap)
        let transform=NSAffineTransform()
        transform.scale(by:CGFloat(pixels)/1024); transform.concat()
        let background=NSBezierPath(roundedRect:NSRect(x:84,y:84,width:856,height:856),xRadius:202,yRadius:202)
        NSGradient(starting:NSColor(srgbRed:0.33,green:0.45,blue:1,alpha:1),
                   ending:NSColor(srgbRed:0.14,green:0.12,blue:0.57,alpha:1))!.draw(in:background,angle:-65)
        let rotate=NSAffineTransform()
        rotate.translateX(by:512,yBy:512);rotate.rotate(byDegrees:38);rotate.concat()
        func link(_ x: CGFloat,_ color: NSColor) {
            let b=NSBezierPath(roundedRect:NSRect(x:x,y:-125,width:375,height:250),xRadius:125,yRadius:125)
            b.lineWidth=76
            color.setStroke()
            b.stroke()
        }
        link(-375,.white)
        link(0,NSColor(srgbRed:0.44,green:0.97,blue:0.90,alpha:1))
        let gap=NSBezierPath(roundedRect:NSRect(x:-145,y:-64,width:290,height:128),xRadius:64,yRadius:64)
        NSColor(srgbRed:0.23,green:0.29,blue:0.79,alpha:1).setFill();gap.fill()
        let stroke=NSBezierPath(roundedRect:NSRect(x:-155,y:-33,width:310,height:66),xRadius:33,yRadius:33)
        NSColor.white.setFill();stroke.fill()
        NSGraphicsContext.restoreGraphicsState()
        let name="icon_\(size)x\(size)"+(factor==2 ? "@2x" : "")+".png"
        try bitmap.representation(using:.png,properties:[:])!.write(to:folder.appendingPathComponent(name))
    }
}
