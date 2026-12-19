import SwiftUI

/// Where the home screen's parts stand (RawlineMobile's MobileHomeLayout, the answers its layout editor gives):
/// the corner buttons ("tiles"), the group picker ("chip") and the connect control ("control"). iOS has no
/// VPN/proxy mode switches, so the editor's switch options are left out.
@MainActor
final class MobileHomeLayout: ObservableObject {
    static let shared = MobileHomeLayout()
    private let store = UserDefaults.standard

    private func bool(_ key: String) -> Bool { store.bool(forKey: key) }
    private func set(_ key: String, _ value: Bool) { objectWillChange.send(); store.set(value, forKey: key) }

    /// The connect control below the list, at the bottom of the screen.
    var controlBottom: Bool { get { bool("qmobileControlBottom") } set { set("qmobileControlBottom", newValue) } }
    /// The group picker at the bottom of the screen.
    var chipBottom: Bool { get { bool("qmobileChipBottom") } set { set("qmobileChipBottom", newValue) } }
    /// The group picker off the screen: its buttons move beside the list's title.
    var chipHidden: Bool { get { bool("qmobileChipHidden") } set { set("qmobileChipHidden", newValue) } }
    /// A smaller connect button.
    var compactControl: Bool { get { bool("qmobileCompactControl") } set { set("qmobileCompactControl", newValue) } }
    /// Smaller corner buttons and group picker.
    var compactTiles: Bool { get { bool("qmobileCompactTiles") } set { set("qmobileCompactTiles", newValue) } }
    /// The tutorial was shown once.
    var tutorialSeen: Bool { get { bool("qmobileLayoutTutorialSeen") } set { set("qmobileLayoutTutorialSeen", newValue) } }

    /// The parts above the list that scroll away with it; the rest stay on the screen.
    var scrollParts: Set<String> {
        get {
            if store.object(forKey: "qmobileScrollParts") == nil { return ["tiles", "chip", "control"] }
            return Set((store.string(forKey: "qmobileScrollParts") ?? "").split(separator: ",").map(String.init))
        }
        set {
            objectWillChange.send()
            store.set(newValue.sorted().joined(separator: ","), forKey: "qmobileScrollParts")
        }
    }

    func scrolls(_ part: String) -> Bool { scrollParts.contains(part) }

    func setScrolls(_ part: String, _ on: Bool) {
        var parts = scrollParts
        if on { parts.insert(part) } else { parts.remove(part) }
        scrollParts = parts
    }

    var tile: CGFloat { compactTiles ? 50 : 62 }
    var orbSize: CGFloat { compactControl ? 190 : 240 }

    func reset() {
        for key in ["qmobileControlBottom", "qmobileChipBottom", "qmobileChipHidden", "qmobileCompactControl", "qmobileCompactTiles", "qmobileScrollParts"] {
            store.removeObject(forKey: key)
        }
        objectWillChange.send()
    }
}

/// RawlineMobile's layout editor: a live miniature of the home screen above the choices for each part.
struct MobileLayoutEditorView: View {
    @ObservedObject private var layout = MobileHomeLayout.shared
    @Environment(\.palette) private var palette
    @State private var tutorial = false

    var body: some View {
        Form {
            Section {
                LayoutPreview().frame(height: 330).frame(maxWidth: .infinity).listRowBackground(Color.clear)
            }
            Section("Кнопка подключения") {
                Picker("Место", selection: Binding(get: { layout.controlBottom }, set: { layout.controlBottom = $0 })) {
                    Text("Над списком").tag(false)
                    Text("Внизу экрана").tag(true)
                }
                Toggle("Компактная", isOn: Binding(get: { layout.compactControl }, set: { layout.compactControl = $0 }))
                if !layout.controlBottom {
                    Toggle("Прокручивается со списком", isOn: Binding(get: { layout.scrolls("control") }, set: { layout.setScrolls("control", $0) }))
                }
            }.mobileRow()
            Section("Выбор группы") {
                Picker("Место", selection: Binding(get: { layout.chipHidden ? 2 : layout.chipBottom ? 1 : 0 }, set: { v in
                    layout.chipHidden = v == 2
                    layout.chipBottom = v == 1
                })) {
                    Text("Сверху").tag(0)
                    Text("Внизу экрана").tag(1)
                    Text("Скрыт").tag(2)
                }
                if !layout.chipHidden, !layout.chipBottom {
                    Toggle("Прокручивается со списком", isOn: Binding(get: { layout.scrolls("chip") }, set: { layout.setScrolls("chip", $0) }))
                }
            }.mobileRow()
            Section("Верхние кнопки") {
                Toggle("Компактные", isOn: Binding(get: { layout.compactTiles }, set: { layout.compactTiles = $0 }))
                Toggle("Прокручиваются со списком", isOn: Binding(get: { layout.scrolls("tiles") }, set: { layout.setScrolls("tiles", $0) }))
            }.mobileRow()
            Section {
                Button("Как это работает") { tutorial = true }
                Button("Вернуть как было", role: .destructive) { layout.reset() }
            }.mobileRow()
        }
        .mobileForm()
        .navigationTitle("Раскладка главного экрана")
        .onAppear { if !layout.tutorialSeen { tutorial = true } }
        .sheet(isPresented: $tutorial) {
            MobileLayoutTutorial { layout.tutorialSeen = true; tutorial = false }.mobileThemed()
        }
    }
}

/// The miniature: the parts as glass blocks in the order the home screen will draw them.
struct LayoutPreview: View {
    @ObservedObject private var layout = MobileHomeLayout.shared
    @Environment(\.palette) private var palette

    var body: some View {
        VStack(spacing: 6) {
            VStack(spacing: 6) {
                if !layout.scrolls("tiles") { tiles }
                if !layout.chipBottom, !layout.chipHidden, !layout.scrolls("chip") { chip }
                if !layout.controlBottom, !layout.scrolls("control") { control }
            }
            VStack(spacing: 6) {
                if layout.scrolls("tiles") { tiles }
                if !layout.chipBottom, !layout.chipHidden, layout.scrolls("chip") { chip }
                if !layout.controlBottom, layout.scrolls("control") { control }
                ForEach(0..<4) { _ in
                    RoundedRectangle(cornerRadius: 8, style: .continuous).fill(palette.solid).frame(height: 20)
                }
                Spacer(minLength: 0)
            }
            .padding(6)
            .overlay(alignment: .topTrailing) {
                Image(systemName: "arrow.up.and.down").font(.caption2).foregroundStyle(palette.muted).padding(4)
            }
            .background(RoundedRectangle(cornerRadius: 12, style: .continuous).strokeBorder(palette.outline, style: StrokeStyle(lineWidth: 1, dash: [4, 3])))
            if layout.controlBottom { control }
            if layout.chipBottom, !layout.chipHidden { chip }
        }
        .padding(10)
        .frame(width: 190)
        .background(palette.background, in: RoundedRectangle(cornerRadius: 24, style: .continuous))
        .overlay(RoundedRectangle(cornerRadius: 24, style: .continuous).strokeBorder(palette.outline))
        .animation(.easeInOut(duration: 0.25), value: layout.scrollParts)
    }

    private var tiles: some View {
        HStack {
            Circle().fill(palette.solid).frame(width: layout.compactTiles ? 16 : 20)
            Spacer()
            Text("Rawline").font(.geologica(9, .bold))
            Spacer()
            Circle().fill(palette.solid).frame(width: layout.compactTiles ? 16 : 20)
        }
    }

    private var chip: some View {
        HStack(spacing: 4) {
            Capsule().fill(palette.solid).frame(height: layout.compactTiles ? 16 : 20)
            Circle().fill(palette.solid).frame(width: layout.compactTiles ? 16 : 20)
        }
    }

    private var control: some View {
        Circle().strokeBorder(palette.text.opacity(0.5), lineWidth: 1.5)
            .background(Circle().fill(palette.solid))
            .frame(width: layout.compactControl ? 44 : 58, height: layout.compactControl ? 44 : 58)
            .frame(maxWidth: .infinity)
    }
}

/// RawlineMobile's MobileLayoutTutorial: a few cards on what each part's choices do.
struct MobileLayoutTutorial: View {
    @Environment(\.palette) private var palette
    let done: () -> Void
    @State private var page = 0

    private let steps: [(String, String, String)] = [
        ("rectangle.3.group", "Части экрана", "Главный экран состоит из верхних кнопок, выбора группы, кнопки подключения и списка серверов."),
        ("arrow.up.and.down", "Прокрутка", "Отмеченные части уезжают вместе со списком, остальные всегда на экране."),
        ("arrow.down.to.line", "Внизу экрана", "Кнопку подключения и выбор группы можно поставить вниз — под палец."),
        ("eye.slash", "Скрыть выбор группы", "Без него кнопки групп и «+» встают рядом с заголовком списка."),
        ("arrow.uturn.backward", "Вернуть как было", "Кнопка внизу настроек возвращает раскладку по умолчанию."),
    ]

    var body: some View {
        MobileScreen {
            VStack(spacing: 20) {
                TabView(selection: $page) {
                    ForEach(steps.indices, id: \.self) { i in
                        VStack(spacing: 18) {
                            Image(systemName: steps[i].0).font(.system(size: 54, weight: .light)).foregroundStyle(palette.accent)
                            Text(steps[i].1).font(.geologica(22, .bold))
                            Text(steps[i].2).font(.geologica(16)).foregroundStyle(palette.muted).multilineTextAlignment(.center)
                        }
                        .padding(28)
                        .frame(maxWidth: .infinity)
                        .glass(MobilePalette.card)
                        .padding(.horizontal, 20)
                        .tag(i)
                    }
                }
                .tabViewStyle(.page(indexDisplayMode: .always))
                .frame(height: 380)
                HStack {
                    Button("Пропустить", action: done).foregroundStyle(palette.muted)
                    Spacer()
                    Button(page == steps.count - 1 ? "Готово" : "Далее") {
                        if page == steps.count - 1 { done() } else { withAnimation { page += 1 } }
                    }
                    .font(.geologica(17, .bold))
                    .foregroundStyle(palette.text)
                }
                .padding(.horizontal, 28)
            }
        }
        .presentationDetents([.medium, .large])
    }
}
