import SwiftUI

struct RegisterView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    @State private var phone = ""
    @State private var captcha = ""
    @State private var password = ""
    @State private var confirmPassword = ""
    @State private var nickName = ""
    @State private var campuses: [Campus] = []
    @State private var selectedCampusId: Int?
    @State private var countdown = 0
    @State private var isSending = false
    @State private var isRegistering = false
    @State private var errorText: String?
    @State private var countTask: Task<Void, Never>?

    var body: some View {
        NavigationStack {
            ZStack {
                Theme.gradDeep.ignoresSafeArea()

                ScrollView(showsIndicators: false) {
                    VStack(alignment: .leading, spacing: 22) {
                        Text("注册账号")
                            .font(.system(size: 28, weight: .heavy))
                            .foregroundStyle(.white)
                        formCard
                    }
                    .padding(.horizontal, 24)
                    .padding(.top, 24)
                    .padding(.bottom, 40)
                }
            }
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { dismiss() }
                        .foregroundStyle(Theme.lime)
                }
            }
            .task { await loadCampuses() }
            .onDisappear { countTask?.cancel() }
            .onChange(of: app.isLoggedIn) { _, loggedIn in
                if loggedIn { dismiss() }
            }
        }
    }

    private var formCard: some View {
        VStack(alignment: .leading, spacing: 16) {
            inputRow(icon: "iphone", placeholder: "手机号（11 位）", text: $phone, secure: false)

            HStack(spacing: 10) {
                inputRow(icon: "number", placeholder: "验证码", text: $captcha, secure: false)
                Button(action: sendCaptcha) {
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

            inputRow(icon: "lock.fill", placeholder: "密码（6–20 位）", text: $password, secure: true)
            inputRow(icon: "lock.rotation", placeholder: "确认密码", text: $confirmPassword, secure: true)
            inputRow(icon: "person.fill", placeholder: "昵称（选填）", text: $nickName, secure: false)

            VStack(alignment: .leading, spacing: 8) {
                Text("校区")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.sub)
                Picker("校区", selection: $selectedCampusId) {
                    ForEach(campuses) { campus in
                        Text(campus.name).tag(Optional(campus.id))
                    }
                }
                .pickerStyle(.menu)
                .tint(Theme.green)
            }

            if let errorText {
                Text(errorText)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.red)
            }

            Button(action: register) {
                HStack(spacing: 8) {
                    if isRegistering {
                        ProgressView().tint(.white)
                    } else {
                        Image(systemName: "person.badge.plus.fill")
                        Text("注册并登录")
                    }
                }
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !isRegistering))
            .disabled(isRegistering)

            Text("演示环境：注册验证码由接口直接返回并自动填入。")
                .font(.system(size: 11))
                .foregroundStyle(Theme.sub)
        }
        .padding(22)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 28, style: .continuous))
    }

    private func inputRow(icon: String, placeholder: String, text: Binding<String>, secure: Bool) -> some View {
        HStack(spacing: 10) {
            Image(systemName: icon)
                .font(.system(size: 15, weight: .medium))
                .foregroundStyle(Theme.green)
                .frame(width: 22)
            if secure {
                SecureField(placeholder, text: text)
                    .font(.system(size: 15, weight: .medium))
            } else {
                TextField(placeholder, text: text)
                    .keyboardType(icon == "iphone" ? .numberPad : .default)
                    .autocorrectionDisabled()
                    .font(.system(size: 15, weight: .medium))
            }
        }
        .padding(.horizontal, 14)
        .frame(height: 50)
        .background(Theme.bg)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    private func loadCampuses() async {
        do {
            campuses = try await APIClient.shared.campuses(schoolId: 1)
            if selectedCampusId == nil {
                selectedCampusId = campuses.first?.id
            }
        } catch {
            errorText = error.localizedDescription
        }
    }

    private func sendCaptcha() {
        let trimmed = phone.trimmingCharacters(in: .whitespaces)
        guard trimmed.count == 11, trimmed.allSatisfy(\.isNumber) else {
            errorText = "请输入 11 位手机号"
            return
        }
        isSending = true
        errorText = nil
        Task {
            do {
                let value = try await APIClient.shared.registerCaptcha(phone: trimmed)
                captcha = String(value)
                app.showToast("验证码 \(value) 已自动填入")
                startCountdown()
            } catch {
                errorText = error.localizedDescription
            }
            isSending = false
        }
    }

    private func register() {
        let trimmedPhone = phone.trimmingCharacters(in: .whitespaces)
        guard trimmedPhone.count == 11, trimmedPhone.allSatisfy(\.isNumber) else {
            errorText = "请输入 11 位手机号"
            return
        }
        guard !captcha.isEmpty else {
            errorText = "请输入验证码"
            return
        }
        guard (6...20).contains(password.count) else {
            errorText = "密码长度需为 6–20 位"
            return
        }
        guard password == confirmPassword else {
            errorText = "两次密码不一致"
            return
        }
        guard let campusId = selectedCampusId else {
            errorText = "请选择校区"
            return
        }
        isRegistering = true
        errorText = nil
        Task {
            do {
                let name = nickName.trimmingCharacters(in: .whitespaces)
                try await app.register(
                    phone: trimmedPhone,
                    password: password,
                    captcha: captcha,
                    nickName: name.isEmpty ? nil : name,
                    schoolId: 1,
                    campusId: campusId
                )
            } catch {
                errorText = error.localizedDescription
            }
            isRegistering = false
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