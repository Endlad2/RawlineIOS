import SwiftUI
import WebKit

struct CaptchaRequest: Identifiable {
    let url: URL
    var id: String { url.absoluteString }
}

/// The VK captcha a native transport (qWDTT) asks for, solved by the user in a web view as on Android
/// (MobileCaptchaController): a page script keeps captchaNotRobot.check's success_token, which goes back
/// to the transport as CAPTCHA_RESULT|<token>.
struct CaptchaView: View {
    let url: URL
    let finish: (String) -> Void

    var body: some View {
        NavigationStack {
            CaptchaWebView(url: url, finish: finish)
                .ignoresSafeArea(edges: .bottom)
                .navigationTitle("Капча VK")
                .navigationBarTitleDisplayMode(.inline)
                .toolbar {
                    ToolbarItem(placement: .cancellationAction) {
                        Button("Отмена") { finish("error:closed") }
                    }
                }
        }
        .interactiveDismissDisabled()
    }
}

private struct CaptchaWebView: UIViewRepresentable {
    let url: URL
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
        // A fresh, non-persistent store: VK cookies stay out of the app's other web content.
        config.websiteDataStore = .nonPersistent()
        config.userContentController.addUserScript(
            WKUserScript(source: Self.intercept, injectionTime: .atDocumentStart, forMainFrameOnly: false))
        let web = WKWebView(frame: .zero, configuration: config)
        context.coordinator.watch(web)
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
