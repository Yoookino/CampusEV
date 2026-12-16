import SwiftUI
import PhotosUI

struct RealNameView: View {
    @EnvironmentObject private var app: AppState

    @State private var info: RealNameInfo?
    @State private var idType = 1
    @State private var realName = ""
    @State private var idNumber = ""
    @State private var studentNo = ""
    @State private var campusId = 1
    @State private var submitting = false
    @State private var pollTask: Task<Void, Never>?

    @State private var frontItem: PhotosPickerItem?
    @State private var backItem: PhotosPickerItem?
    @State private var cardItem: PhotosPickerItem?
    @State private var frontURL = ""
    @State private var backURL = ""
    @State private var cardURL = ""

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                content
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("实名认证")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await fetch()
            startPollingIfNeeded()
        }
        .onDisappear { pollTask?.cancel() }
        .onChange(of: frontItem) { _, item in upload(item: item) { frontURL = $0 } }
        .onChange(of: backItem) { _, item in upload(item: item) { backURL = $0 } }
        .onChange(of: cardItem) { _, item in upload(item: item) { cardURL = $0 } }
    }

    @ViewBuilder
    private var content: some View {
        let status = info?.status ?? 0
        if status == 2 {
            approvedCard
        } else if status == 1 {
            pendingCard
        } else {
            formCard(rejected: status == 3)
        }
    }

    private var approvedCard: some View {
        VStack(alignment: .leading, spacing: 12) {
            Label("已认证", systemImage: "checkmark.seal.fill")
                .font(.system(size: 18, weight: .bold))
                .foregroundStyle(Theme.green)
            row("姓名", info?.realName ?? "—")
            row("证件号", info?.idNumber ?? "—")
            row("学号", info?.studentNo ?? "—")
            row("审核时间", DateText.short(info?.reviewedAt))
        }
        .card()
    }

    private var pendingCard: some View {
        VStack(spacing: 14) {
            ProgressView()
            Text("审核中")
                .font(.system(size: 17, weight: .bold))
            Text("已提交，等待审核（约 10 秒自动通过）")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
                .multilineTextAlignment(.center)
        }
        .frame(maxWidth: .infinity)
        .card(padding: 24)
    }

    private func formCard(rejected: Bool) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            if rejected, let reason = info?.rejectReason, !reason.isEmpty {
                Text("驳回原因：\(reason)")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.red)
            }
            Picker("证件类型", selection: $idType) {
                Text("身份证").tag(1)
                Text("护照").tag(2)
            }
            TextField("真实姓名", text: $realName)
                .textFieldStyle(.roundedBorder)
            TextField("证件号码", text: $idNumber)
                .textFieldStyle(.roundedBorder)
            TextField("学号", text: $studentNo)
                .textFieldStyle(.roundedBorder)
            Picker("校区", selection: $campusId) {
                ForEach(app.campuses) { c in
                    Text(c.name).tag(c.id)
                }
            }
            photoRow("证件正面", item: $frontItem, uploaded: frontURL)
            photoRow("证件反面", item: $backItem, uploaded: backURL)
            photoRow("学生证", item: $cardItem, uploaded: cardURL)
            Button {
                Task { await submit() }
            } label: {
                HStack {
                    if submitting { ProgressView().tint(.white) }
                    Text("提交认证")
                }
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !submitting))
            .disabled(submitting)
        }
        .card()
        .onAppear {
            if campusId == 1, let id = app.campusId { campusId = id }
        }
    }

    private func photoRow(_ title: String, item: Binding<PhotosPickerItem?>, uploaded: String) -> some View {
        HStack {
            Text(title)
                .font(.system(size: 13))
            Spacer()
            PhotosPicker(selection: item, matching: .images) {
                Text(uploaded.isEmpty ? "选择照片" : "已上传")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.green)
            }
        }
    }

    private func row(_ title: String, _ value: String) -> some View {
        HStack {
            Text(title).foregroundStyle(Theme.sub)
            Spacer()
            Text(value).fontWeight(.medium)
        }
        .font(.system(size: 13))
    }

    private func fetch() async {
        do {
            info = try await APIClient.shared.realNameMe()
            if info == nil { info = nil }
            await app.refreshProfile()
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private func startPollingIfNeeded() {
        pollTask?.cancel()
        pollTask = Task {
            while !Task.isCancelled {
                try? await Task.sleep(nanoseconds: 2_000_000_000)
                guard !Task.isCancelled else { break }
                let st = info?.status ?? 0
                if st == 1 || st == 0 && info == nil {
                    await fetch()
                    if (info?.status ?? 0) == 2 {
                        await app.refreshProfile()
                        break
                    }
                } else if st == 2 {
                    break
                }
            }
        }
    }

    private func submit() async {
        submitting = true
        defer { submitting = false }
        var body: [String: Any] = [
            "idType": idType,
            "realName": realName,
            "idNumber": idNumber,
            "studentNo": studentNo,
            "schoolId": 1,
            "campusId": campusId
        ]
        if !frontURL.isEmpty { body["idFrontImg"] = frontURL }
        if !backURL.isEmpty { body["idBackImg"] = backURL }
        if !cardURL.isEmpty { body["studentCardImg"] = cardURL }
        do {
            try await APIClient.shared.submitRealName(body)
            app.showToast("已提交，等待审核")
            await fetch()
            startPollingIfNeeded()
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private func upload(item: PhotosPickerItem?, onDone: @escaping (String) -> Void) {
        guard let item else { return }
        Task {
            if let data = try? await item.loadTransferable(type: Data.self) {
                do {
                    let jpeg = UIImage(data: data)?.jpegData(compressionQuality: 0.82) ?? data
                    let url = try await APIClient.shared.uploadImage(data: jpeg, filename: "id.jpg")
                    onDone(url)
                } catch {
                    app.showToast(error.localizedDescription)
                }
            }
        }
    }
}