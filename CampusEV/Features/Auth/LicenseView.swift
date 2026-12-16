import SwiftUI
import PhotosUI

struct LicenseView: View {
    @EnvironmentObject private var app: AppState

    @State private var info: DriverLicenseInfo?
    @State private var licenseClass = "D"
    @State private var licenseNo = ""
    @State private var validFrom = Date()
    @State private var validUntil = Calendar.current.date(byAdding: .year, value: 6, to: Date()) ?? Date()
    @State private var photoItem: PhotosPickerItem?
    @State private var imagePath = ""
    @State private var submitting = false
    @State private var pollTask: Task<Void, Never>?

    private let classes = ["D", "E", "F"]

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                hintCard
                content
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("驾驶证")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await fetch()
            startPollingIfNeeded()
        }
        .onDisappear { pollTask?.cancel() }
        .onChange(of: photoItem) { _, item in
            guard let item else { return }
            Task {
                if let data = try? await item.loadTransferable(type: Data.self) {
                    do {
                        let jpeg = UIImage(data: data)?.jpegData(compressionQuality: 0.82) ?? data
                        imagePath = try await APIClient.shared.uploadImage(data: jpeg, filename: "license.jpg")
                    } catch {
                        app.showToast(error.localizedDescription)
                    }
                }
            }
        }
    }

    @ViewBuilder
    private var hintCard: some View {
        let status = info?.status ?? app.licenseStatus
        let message: String = {
            if status == 4 {
                return "已过期，当前限速 25 km/h。请重新提交驾驶证。"
            }
            if status == 2 {
                return "当前可享限速 40 km/h"
            }
            return "当前限速 25 km/h，上传 D/E/F 驾照可提升至 40 km/h"
        }()
        Text(message)
            .font(.system(size: 12))
            .foregroundStyle(Theme.deep)
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(14)
            .background(Theme.mint)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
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
                .foregroundStyle(Theme.green)
                .font(.system(size: 18, weight: .bold))
            row("准驾车型", info?.licenseClass ?? "—")
            row("有效期", "\(info?.validFrom ?? "—") 至 \(info?.validUntil ?? "—")")
            row("审核时间", DateText.short(info?.reviewedAt))
        }
        .card()
    }

    private var pendingCard: some View {
        VStack(spacing: 14) {
            ProgressView()
            Text("审核中")
                .font(.system(size: 17, weight: .bold))
            Text("约 10 秒自动通过")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
        }
        .frame(maxWidth: .infinity)
        .card(padding: 24)
    }

    private func formCard(rejected: Bool) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            if rejected, let reason = info?.rejectReason, !reason.isEmpty {
                Text("驳回：\(reason)")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.red)
            }
            Picker("准驾车型", selection: $licenseClass) {
                ForEach(classes, id: \.self) { Text($0).tag($0) }
            }
            TextField("驾照号", text: $licenseNo)
                .textFieldStyle(.roundedBorder)
            DatePicker("有效期起", selection: $validFrom, displayedComponents: .date)
            DatePicker("有效期止", selection: $validUntil, displayedComponents: .date)
            HStack {
                Text("驾照照片")
                Spacer()
                PhotosPicker(selection: $photoItem, matching: .images) {
                    Text(imagePath.isEmpty ? "选择照片" : "已上传")
                        .foregroundStyle(Theme.green)
                }
            }
            Button {
                Task { await submit() }
            } label: {
                HStack {
                    if submitting { ProgressView().tint(.white) }
                    Text("提交")
                }
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !submitting))
        }
        .card()
    }

    private func row(_ title: String, _ value: String) -> some View {
        HStack {
            Text(title).foregroundStyle(Theme.sub)
            Spacer()
            Text(value)
        }
        .font(.system(size: 13))
    }

    private func fetch() async {
        do {
            info = try await APIClient.shared.licenseMe()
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
                let st = info?.status ?? 0
                if st == 1 {
                    await fetch()
                    if info?.status == 2 {
                        await app.refreshProfile()
                        break
                    }
                } else {
                    break
                }
            }
        }
    }

    private func submit() async {
        submitting = true
        defer { submitting = false }
        let fmt = DateFormatter()
        fmt.dateFormat = "yyyy-MM-dd"
        var body: [String: Any] = [
            "licenseClass": licenseClass,
            "licenseNo": licenseNo,
            "validFrom": fmt.string(from: validFrom),
            "validUntil": fmt.string(from: validUntil)
        ]
        if !imagePath.isEmpty { body["imagePath"] = imagePath }
        do {
            try await APIClient.shared.submitLicense(body)
            app.showToast("已提交，等待审核")
            await fetch()
            startPollingIfNeeded()
        } catch {
            app.showToast(error.localizedDescription)
        }
    }
}