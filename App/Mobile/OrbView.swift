import Foundation
import SwiftUI
import UIKit

/// RawlineMobile's connect button (MobileOrbArtwork): a disc whose edge is a slow wave, stronger once connected,
/// with rings travelling out of it; while connecting a bright stroke runs round the edge. Everything eases between
/// the states.
struct OrbView: View {
    @Environment(\.palette) private var palette
    @Environment(\.accessibilityReduceMotion) private var reduceMotion
    @Environment(\.orbPressed) private var pressed
    let connected: Bool
    let connecting: Bool

    @State private var model = OrbModel()
    @StateObject private var clock = OrbClock()

    var body: some View {
        // Driven by the screen's own refresh (CADisplayLink, ProMotion included), as RawlineMobile's
        // postInvalidateOnAnimation. A TimelineView inside the button's label was not ticking: the orb drew only
        // when the state changed, so connecting jumped between two frames.
        let now = clock.now
        Canvas { canvas, size in
            model.step(now: now, connected: connected, connecting: connecting, pressed: pressed, animated: !reduceMotion)
            draw(&canvas, size: size, now: now)
        }
        .drawingGroup()
        .onAppear { clock.running = !reduceMotion }
        .onDisappear { clock.running = false }
        .onChange(of: reduceMotion) { clock.running = !$0 }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.didEnterBackgroundNotification)) { _ in clock.running = false }
        .onReceive(NotificationCenter.default.publisher(for: UIApplication.willEnterForegroundNotification)) { _ in clock.running = !reduceMotion }
    }

    private func draw(_ canvas: inout GraphicsContext, size: CGSize, now: Date) {
        let m = model
        let cx = size.width / 2, cy = size.height / 2
        // The disc: about 107 pt across in a 220 pt square, as on a 1080 px Android screen.
        // Only the disc gives under the finger (RawlineMobile: pressScale 0.92), the rest stays put.
        let base = min(size.width, size.height) * 0.245 * m.press
        let ink = palette.text
        let day = palette.light

        // Rings leaving the edge.
        if m.lit > 0.01 && !reduceMotion {
            let cycle = 3.4
            let t = now.timeIntervalSinceReferenceDate
            for index in 0..<3 {
                let travel = (t.truncatingRemainder(dividingBy: cycle) / cycle + Double(index) / 3).truncatingRemainder(dividingBy: 1)
                let r = base * (1.08 + 0.5 * travel)
                let alpha = (1 - travel) * (1 - travel) * 70 / 255 * m.wave
                canvas.stroke(Path(ellipseIn: CGRect(x: cx - r, y: cy - r, width: 2 * r, height: 2 * r)),
                              with: .color(ink.opacity(alpha)), lineWidth: 1)
            }
        }
        // A soft light behind the disc grows with the connection.
        if m.lit > 0.01 {
            let r = base * 1.55
            canvas.fill(Path(ellipseIn: CGRect(x: cx - r, y: cy - r, width: 2 * r, height: 2 * r)),
                        with: .radialGradient(Gradient(colors: [ink.opacity(34 / 255 * m.lit), .clear]),
                                              center: CGPoint(x: cx, y: cy), startRadius: 0, endRadius: r))
        }
        // The wavy edge.
        var edge = Path()
        let steps = 144
        for step in 0...steps {
            let theta = Double(step) * 2 * Double.pi / Double(steps)
            let swell: Double = 1 + m.wave * 0.06 * sin(8 * theta + m.phase * 8) + m.wave * 0.02 * sin(3 * theta - m.phase * 3)
            let r = base * CGFloat(swell)
            let p = CGPoint(x: cx + r * CGFloat(Foundation.cos(theta)), y: cy + r * CGFloat(Foundation.sin(theta)))
            if step == 0 { edge.move(to: p) } else { edge.addLine(to: p) }
        }
        edge.closeSubpath()
        let bodyAlpha = day ? 1 : (127 + 128 * m.lit) / 255
        // A drop: thin at the top, gathering light low in its body.
        canvas.fill(edge, with: .radialGradient(
            Gradient(colors: day ? [Color(white: 1, opacity: 235 / 255), Color(red: 232 / 255, green: 232 / 255, blue: 240 / 255, opacity: 120 / 255)]
                                 : [Color(white: 1, opacity: 60 / 255 * bodyAlpha), Color(white: 1, opacity: 16 / 255 * bodyAlpha)]),
            center: CGPoint(x: cx, y: cy + base * 0.62), startRadius: 0, endRadius: base * 1.5))
        // The bright patch high on the left.
        let light: Double = 241.0 * Double.pi / 180
        canvas.fill(edge, with: .radialGradient(
            Gradient(colors: [Color(white: 1, opacity: (day ? 200 : 60) / 255), .clear]),
            center: CGPoint(x: cx + base * 0.7 * CGFloat(Foundation.cos(light)), y: cy + base * 0.7 * CGFloat(Foundation.sin(light))), startRadius: 0, endRadius: base * 0.8))
        // The caustic glow low in the body.
        let causticAlpha = day ? 22.0 / 255 : 80.0 / 255 * (108 + 147 * m.lit) / 255
        canvas.fill(edge, with: .radialGradient(
            Gradient(colors: [(day ? Color.black : Color.white).opacity(causticAlpha), .clear]),
            center: CGPoint(x: cx, y: cy + base * 1.05), startRadius: 0, endRadius: base * 0.85))
        // The rim.
        canvas.stroke(edge, with: .linearGradient(
            Gradient(colors: [(day ? Color.black : Color.white).opacity((day ? 34 : 190) / 255),
                              (day ? Color.black : Color.white).opacity((day ? 16 : 46) / 255)]),
            startPoint: CGPoint(x: cx, y: cy - base), endPoint: CGPoint(x: cx, y: cy + base)), lineWidth: 1.2)
        // The stroke that runs round while connecting.
        if m.spin > 0.01 {
            let ring = base * 1.14
            var arc = Path()
            let start = Angle.degrees(m.angle * 2)
            arc.addArc(center: CGPoint(x: cx, y: cy), radius: ring, startAngle: start, endAngle: start + .degrees(225), clockwise: false)
            canvas.stroke(arc, with: .conicGradient(Gradient(stops: [.init(color: .clear, location: 0), .init(color: ink.opacity(m.spin), location: 0.62),
                                                                      .init(color: .clear, location: 0.63)]),
                                                    center: CGPoint(x: cx, y: cy), angle: start),
                          style: StrokeStyle(lineWidth: 3, lineCap: .round))
        }
        // The power symbol.
        let glyph = base * 0.34
        let symbol = Color(uiColor: UIColor(palette.muted).blended(with: UIColor(ink), fraction: m.lit))
        var power = Path()
        power.addArc(center: CGPoint(x: cx, y: cy), radius: glyph, startAngle: .degrees(-55), endAngle: .degrees(235), clockwise: false)
        power.move(to: CGPoint(x: cx, y: cy - glyph * 1.3))
        power.addLine(to: CGPoint(x: cx, y: cy - glyph * 0.15))
        canvas.stroke(power, with: .color(symbol), style: StrokeStyle(lineWidth: base * 0.055, lineCap: .round))
    }
}

/// Ticks once per screen refresh while the orb is on screen; the orb redraws on every tick.
final class OrbClock: ObservableObject {
    @Published private(set) var now = Date()
    private var link: CADisplayLink?

    var running = false {
        didSet {
            guard running != oldValue else { return }
            if running {
                let link = CADisplayLink(target: Proxy(self), selector: #selector(Proxy.tick))
                link.preferredFrameRateRange = CAFrameRateRange(minimum: 30, maximum: 120, preferred: 120)
                link.add(to: .main, forMode: .common)
                self.link = link
            } else {
                link?.invalidate()
                link = nil
            }
        }
    }

    deinit { link?.invalidate() }

    /// The link holds its target strongly; the proxy keeps the clock free to go away with the view.
    private final class Proxy: NSObject {
        weak var clock: OrbClock?
        init(_ clock: OrbClock) { self.clock = clock }
        @objc func tick() { clock?.now = Date() }
    }
}

/// The eased state of the orb, kept across frames.
final class OrbModel {
    var wave = 0.3, spin = 0.0, lit = 0.0, angle = 0.0, phase = 0.0, press = 1.0
    private var last: Date?

    private func ease(_ value: Double, _ target: Double, _ dt: Double, _ ms: Double) -> Double {
        let next = value + (target - value) * (1 - exp(-dt / ms))
        return abs(next - target) < 0.004 ? target : next
    }

    func step(now: Date, connected: Bool, connecting: Bool, pressed: Bool, animated: Bool) {
        let dt = last.map { min(100, max(1, now.timeIntervalSince($0) * 1000)) } ?? 8
        last = now
        let waveTo = connected ? 1.0 : connecting ? 0.6 : 0.3
        let spinTo = connecting ? 1.0 : 0
        let litTo = connected || connecting ? 1.0 : 0
        let pressTo = pressed ? 0.92 : 1.0
        guard animated else { wave = waveTo; spin = spinTo; lit = litTo; press = pressTo; return }
        wave = ease(wave, waveTo, dt, 320); spin = ease(spin, spinTo, dt, 240); lit = ease(lit, litTo, dt, 260)
        // Down in about 90 ms, back in about 150 ms, decelerating (RawlineMobile's press animator).
        press = ease(press, pressTo, dt, pressed ? 30 : 50)
        angle = (angle + dt * (0.14 + 0.24 * spin)).truncatingRemainder(dividingBy: 360)
        phase = (phase + dt * (0.00035 + 0.001 * spin)).truncatingRemainder(dividingBy: 2 * .pi)
    }
}

/// The connect button's press, handed to the orb so only its disc scales (OrbButtonStyle).
private struct OrbPressedKey: EnvironmentKey { static let defaultValue = false }

extension EnvironmentValues {
    var orbPressed: Bool {
        get { self[OrbPressedKey.self] }
        set { self[OrbPressedKey.self] = newValue }
    }
}

struct OrbButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .environment(\.orbPressed, configuration.isPressed)
            .contentShape(Circle())
    }
}

extension UIColor {
    func blended(with other: UIColor, fraction: Double) -> UIColor {
        var r1: CGFloat = 0, g1: CGFloat = 0, b1: CGFloat = 0, a1: CGFloat = 0
        var r2: CGFloat = 0, g2: CGFloat = 0, b2: CGFloat = 0, a2: CGFloat = 0
        getRed(&r1, green: &g1, blue: &b1, alpha: &a1)
        other.getRed(&r2, green: &g2, blue: &b2, alpha: &a2)
        let f = CGFloat(max(0, min(1, fraction)))
        return UIColor(red: r1 + (r2 - r1) * f, green: g1 + (g2 - g1) * f, blue: b1 + (b2 - b1) * f, alpha: a1 + (a2 - a1) * f)
    }
}
