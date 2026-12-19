import SwiftUI
import WebKit

struct CaptchaRequest: Identifiable {
    let url: URL
    /// OpenFlux's provider check: the page's cookies go back instead of VK's success_token.
    var cookies = false
    var id: String { url.absoluteString }
}

/// The VK captcha a native transport (qWDTT) asks for, solved by the user in a web view as on Android
/// (MobileCaptchaController): a page script keeps captchaNotRobot.check's success_token, which goes back
/// to the transport as CAPTCHA_RESULT|<token>.
struct CaptchaView: View {
    let request: CaptchaRequest
    let finish: (String) -> Void
    @State private var store = WKWebsiteDataStore.nonPersistent()
    @State private var notYet = false

    var body: some View {
        NavigationStack {
            CaptchaWebView(url: request.url, store: store, watchToken: !request.cookies, finish: finish)
                .ignoresSafeArea(edges: .bottom)
                .navigationTitle(request.cookies ? "Проверка Яндекса" : "Капча VK")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button(request.cookies ? "Позже" : "Отмена") { finish("error:closed") }
                    }
                    if request.cookies {
                        ToolbarItem(placement: .confirmationAction) {
                            Button("Готово") { submitCookies() }
                        }
                    }
                }
                .alert("Проверка ещё не пройдена", isPresented: $notYet) { Button("OK", role: .cancel) {} }
        }
        .interactiveDismissDisabled()
    }

    /// The page's cookies as one Cookie header, as MobileCaptchaController.cookies() sends them.
    private func submitCookies() {
        store.httpCookieStore.getAllCookies { cookies in
            let header = cookies.filter { Self.providerHost($0.domain) }
                .map { "\($0.name)=\($0.value)" }.joined(separator: "; ")
            if header.isEmpty || header.count > 16384 || header.contains("\n") || header.contains("\r") {
                notYet = true
            } else {
                finish(header)
            }
        }
    }

    private static func providerHost(_ domain: String) -> Bool {
        let host = domain.trimmingCharacters(in: CharacterSet(charactersIn: ".")).lowercased()
        return ["yandex.ru", "yandex.com", "yandex.net", "ya.ru"].contains { host == $0 || host.hasSuffix("." + $0) }
    }
}

private struct CaptchaWebView: UIViewRepresentable {
    let url: URL
    let store: WKWebsiteDataStore
    let watchToken: Bool
    let finish: (String) -> Void

    // Same hook as RawlineMobile's MobileCaptchaController.INTERCEPT: only the captcha API's success field.
    private static let intercept = """
    (() => {
      if (window.__rawlineCaptchaHook) return; window.__rawlineCaptchaHook = true;
      const receive = (text) => { try { const r = JSON.parse(text); const t = r.response?.success_token;
        if (typeof t === 'string') window.__rawlineCaptchaToken = t; } catch (e) {} };
      const fetchOriginal = window.fetch;
      window.fetch = async function (...args) { const response = await fetchOriginal.apply(this, args);
        if (response.url.includes('captchaNotRobot.check')) response.clone().text().then(receive); return response; };
      const sendOriginal = XMLHttpRequest.prototype.send;
      XMLHttpRequest.prototype.send = function (...args) { this.addEventListener('load', () => {
        if (this.responseURL.includes('captchaNotRobot.check') && (!this.responseType || this.responseType === 'text'))
          receive(this.responseText); }); return sendOriginal.apply(this, args); };
    })();
    """

    func makeCoordinator() -> Coordinator { Coordinator(finish: finish) }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        // A fresh, non-persistent store: provider cookies stay out of the app's other web content.
        config.websiteDataStore = store
        config.userContentController.addUserScript(
            WKUserScript(source: Self.intercept, injectionTime: .atDocumentStart, forMainFrameOnly: false))
        let web = WKWebView(frame: .zero, configuration: config)
        if watchToken {
            context.coordinator.watch(web)
        }
        web.load(URLRequest(url: url))
        return web
    }

    func updateUIView(_ web: WKWebView, context: Context) {}

    static func dismantleUIView(_ web: WKWebView, coordinator: Coordinator) {
        coordinator.timer?.invalidate()
    }

    final class Coordinator {
        let finish: (String) -> Void
        var timer: Timer?
        private var done = false

        init(finish: @escaping (String) -> Void) { self.finish = finish }

        func watch(_ web: WKWebView) {
            timer = Timer.scheduledTimer(withTimeInterval: 0.5, repeats: true) { [weak self, weak web] _ in
                guard let self, let web, !self.done else { return }
                web.evaluateJavaScript("window.__rawlineCaptchaToken || null") { value, _ in
                    guard let token = value as? String, !token.isEmpty, !token.contains("|"),
                          !token.contains("\n"), !self.done else { return }
                    self.done = true
                    self.timer?.invalidate()
                    self.finish(token)
                }
            }
        }
    }
}
