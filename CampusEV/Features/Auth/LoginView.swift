import SwiftUI

struct LoginView: View {
    @EnvironmentObject private var app: AppState

    @State private var phone = "13812340721"
    @State private var code = ""
    @State private var countdown = 0
    @State private var isSending = false
    @State private var isLoggingIn = false
    @State private var errorText: String?
    @State private var countTask: Task<Void, Never>?
    @State private var showRegister = false

    @FocusState private var focused: Field?

    private enum Field { case phone, code }

    var body: some View {
        ZStack {
            Theme.gradDeep.ignoresSafeArea()

            Circle()
                .fill(Theme.green.opacity(0.18))
                .frame(width: 320, height: 320)
                .blur(radius: 10)
                .offset(x: 150, y: -260)
            Circle()
                .fill(Theme.lime.opacity(0.12))
                .frame(width: 260, height: 260)
                .blur(radius: 20)
                .offset(x: -140, y: 300)

            ScrollView(showsIndicators: false) {
                VStack(alignment: .leading, spacing: 28) {
                    brand
                    formCard
                    footer
                }
                .padding(.horizontal, 24)
                .padding(.top, 64)
                .padding(.bottom, 40)
            }
        }
        .onDisappear { countTask?.cancel() }
        .sheet(isPresented: $showRegister) {
            RegisterView()
                .environmentObject(app)
        }
        .onAppear {
            #if DEBUG
            if ProcessInfo.processInfo.environment["CAMPUS_OPEN"] == "register" {
                showRegister = true
            }
            #endif
        }
    }

    private var brand: some View {
        VStack(alignment: .leading, spacing: 14) {
            CarImageView(path: "/uploads/seed/banner-campus.jpg", height: 148, corner: 22)

            VStack(alignment: .leading, spacing: 6) {
                Text("校园电驴")
                    .font(.system(size: 34, weight: .heavy))
                    .foregroundStyle(.white)
                Text("共享电动车 · 充电与运维")
                    .font(.system(size: 14, weight: .medium))
                    .foregroundStyle(.white.opacity(0.65))
            }
        }
    }

    private var formCard: some View {
        VStack(alignment: .leading, spacing: 18) {
            Text("手机号登录")
                .font(.system(size: 18, weight: .bold))
                .foregroundStyle(Theme.ink)

            fieldRow(icon: "iphone", placeholder: "手机号", text: $phone, keyboard: .numberPad)
                .focused($focused, equals: .phone)

            HStack(spacing: 10) {
                fieldRow(icon: "lock.shield", placeholder: "短信验证码", text: $code, keyboard: .numberPad)
                    .focused($focused, equals: .code)

                Button(action: sendCode) {
                    Group {
                        if isSending {
                            ProgressView().tint(.white)
                        } else {
                            Text(countdown > 0 ? "\(countdown)s" : "获取验证码")
                                .font(.system(size: 13, weight: .semibold))
                        }
                    }
                    .foregroundStyle(.white)
                    .frame(width: 96, height: 48)
                    .background(countdown > 0 || isSending ? Color.gray.opacity(0.4) : Theme.green)
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                }
                .disabled(countdown > 0 || isSending)
            }

            if let errorText {
                Text(errorText)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.red)
            }

            Button(action: login) {
                HStack(spacing: 8) {
                    if isLoggingIn {
                        ProgressView().tint(.white)
                    } else {
                        Image(systemName: "arrow.right.circle.fill")
                        Text("登录校园电驴")
                    }
                }
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !isLoggingIn))
            .disabled(isLoggingIn)

            Text("演示环境：验证码由服务端接口直接返回，点击「获取验证码」后会自动填入。")
                .font(.system(size: 11))
                .foregroundStyle(Theme.sub)
                .lineSpacing(3)

            Button {
                showRegister = true
            } label: {
                Text("还没有账号？立即注册")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.green)
                    .frame(maxWidth: .infinity)
                    .padding(.top, 4)
            }
        }
        .padding(22)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 28, style: .continuous))
        .shadow(color: .black.opacity(0.25), radius: 30, y: 16)
    }

    private var footer: some View {
        VStack(alignment: .leading, spacing: 6) {
            Text("连接远程服务")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(.white.opacity(0.5))
            Text("124.93.196.45:10001 · /dev-api")
                .font(.system(size: 11, design: .monospaced))
                .foregroundStyle(.white.opacity(0.35))
        }
    }

    private func fieldRow(
        icon: String,
        placeholder: String,
        text: Binding<String>,
        keyboard: UIKeyboardType
    ) -> some View {
        HStack(spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(Theme.green)
                .frame(width: 22)
            TextField(placeholder, text: text)
                .keyboardType(keyboard)
                .textContentType(.telephoneNumber)
                .autocorrectionDisabled()
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(Theme.ink)
        }
        .padding(.horizontal, 14)
        .frame(height: 50)
        .background(Theme.bg)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    // MARK: - Actions

    private func sendCode() {
        guard phone.count >= 6 else {
            errorText = "请输入正确的手机号"
            return
        }
        focused = nil
        isSending = true
        errorText = nil

        Task {
            do {
                let value = try await APIClient.shared.smsCaptcha(phone: phone)
                code = String(value)
                app.showToast("验证码 \(value) 已自动填入")
                startCountdown()
            } catch {
                errorText = error.localizedDescription
            }
            isSending = false
        }
    }

    private func login() {
        guard !phone.isEmpty, !code.isEmpty else {
            errorText = "请填写手机号和验证码"
            return
        }
        focused = nil
        isLoggingIn = true
        errorText = nil

        Task {
            do {
                try await app.login(mobile: phone, code: code)
            } catch {
                errorText = error.localizedDescription
            }
            isLoggingIn = false
        }
    }

    private func startCountdown() {
        countdown = 60
        countTask?.cancel()
        countTask = Task { @MainActor in
            while countdown > 0 {
                try? await Task.sleep(nanoseconds: 1_000_000_000)
                if Task.isCancelled { return }
                countdown -= 1
            }
        }
    }
}
