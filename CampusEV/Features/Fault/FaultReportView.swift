import SwiftUI
import PhotosUI

struct FaultReportView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    var presetCar: BsCar? = nil

    @State private var reports: [FaultReport] = []
    @State private var selectedCarId: Int?
    @State private var faultType = 1
    @State private var descriptionText = ""
    @State private var locationText = ""
    @State private var imageURLs: [String] = []
    @State private var photoItem: PhotosPickerItem?
    @State private var isLoading = false
    @State private var isSubmitting = false

    private let faultTypes: [(Int, String)] = [
        (1, "刹车"), (2, "车灯"), (3, "轮胎"),
        (4, "电池"), (5, "车架"), (6, "其他")
    ]

    private var carOptions: [BsCar] {
        var list = app.fleet
        if let presetCar, !list.contains(where: { $0.carId == presetCar.carId }) {
            list.insert(presetCar, at: 0)
        }
        if list.isEmpty { list = app.myCars }
        return list
    }

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    introCard
                    formSection
                    listSection
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 28)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("故障申报")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { dismiss() }
                        .foregroundStyle(Theme.green)
                }
            }
            .task {
                if selectedCarId == nil {
                    selectedCarId = presetCar?.carId ?? carOptions.first?.carId
                }
                await reload()
            }
            .refreshable { await reload() }
            .onChange(of: photoItem) { _, item in
                guard let item else { return }
                Task { await uploadPhoto(item) }
            }
        }
    }

    private var introCard: some View {
        HStack(spacing: 12) {
            Image(systemName: "exclamationmark.triangle.fill")
                .font(.system(size: 22))
                .foregroundStyle(Theme.orange)
            Text("普通扫码 / 月卡用户车辆故障申报；月租用户请使用维保预约")
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(Theme.sub)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card(padding: 14)
    }

    private var formSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "新建申报")

            VStack(alignment: .leading, spacing: 10) {
                Text("车辆")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.sub)
                Picker("车辆", selection: $selectedCarId) {
                    ForEach(carOptions) { car in
                        Text("\(car.title) \(car.licenseTag ?? "")")
                            .tag(Optional(car.carId))
                    }
                }
                .pickerStyle(.menu)
                .tint(Theme.green)

                Text("故障类型")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.sub)
                Picker("故障类型", selection: $faultType) {
                    ForEach(faultTypes, id: \.0) { type in
                        Text(type.1).tag(type.0)
                    }
                }
                .pickerStyle(.menu)
                .tint(Theme.green)

                Text("故障描述（必填）")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.sub)
                TextEditor(text: $descriptionText)
                    .font(.system(size: 14))
                    .frame(minHeight: 88)
                    .padding(8)
                    .background(Theme.bg)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
                    .onChange(of: descriptionText) { _, value in
                        if value.count > 500 {
                            descriptionText = String(value.prefix(500))
                        }
                    }

                TextField("地点描述（选填）", text: $locationText)
                    .font(.system(size: 14))
                    .padding(.horizontal, 12)
                    .frame(height: 44)
                    .background(Theme.bg)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))

                HStack {
                    PhotosPicker(selection: $photoItem, matching: .images) {
                        Label(imageURLs.isEmpty ? "添加照片（选填）" : "已选 1 张照片", systemImage: "photo")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Theme.green)
                    }
                    Spacer()
                }

                Button {
                    submit()
                } label: {
                    HStack(spacing: 8) {
                        if isSubmitting {
                            ProgressView().tint(.white)
                        } else {
                            Image(systemName: "paperplane.fill")
                            Text("提交申报")
                        }
                    }
                }
                .buttonStyle(PrimaryButtonStyle(enabled: canSubmit && !isSubmitting))
                .disabled(!canSubmit || isSubmitting)
            }
            .card(padding: 14)
        }
    }

    private var listSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "我的申报")

            if isLoading && reports.isEmpty {
                LoadingRow(text: "加载申报记录")
                    .card()
            } else if reports.isEmpty {
                EmptyStateView(icon: "doc.text", title: "暂无申报记录")
                    .card()
            } else {
                VStack(spacing: 10) {
                    ForEach(reports) { report in
                        reportCard(report)
                    }
                }
            }
        }
    }

    private func reportCard(_ report: FaultReport) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(report.reportNo ?? "—")
                    .font(.system(size: 12, weight: .semibold, design: .monospaced))
                    .foregroundStyle(Theme.ink)
                Spacer()
                StatusChip(text: report.statusLabel ?? "—", color: faultStatusColor(report.status))
            }
            HStack(spacing: 8) {
                PlateView(plate: report.licenseTag ?? "", nature: 1, compact: true)
                Text(report.carName ?? "")
                    .font(.system(size: 13, weight: .medium))
                    .lineLimit(1)
            }
            if let typeLabel = report.faultTypeLabel {
                Text(typeLabel)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.deep)
            }
            Text(report.description ?? "")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
                .lineLimit(2)
            if let loc = report.locationText, !loc.isEmpty {
                Text("地点：\(loc)")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
            }
            Text(DateText.short(report.createTime))
                .font(.system(size: 10))
                .foregroundStyle(Theme.sub)
            if let remark = report.handleRemark, !remark.isEmpty {
                Text("处理备注：\(remark)")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.ink)
            }
        }
        .card(padding: 14)
    }

    private var canSubmit: Bool {
        selectedCarId != nil && !descriptionText.trimmingCharacters(in: .whitespacesAndNewlines).isEmpty
    }

    private func faultStatusColor(_ status: Int?) -> Color {
        switch status {
        case 0: return Theme.orange
        case 1: return Theme.blue
        case 2: return Theme.green
        case 3: return Theme.red
        default: return Theme.sub
        }
    }

    private func reload() async {
        isLoading = true
        defer { isLoading = false }
        do {
            reports = try await APIClient.shared.faultReports()
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private func uploadPhoto(_ item: PhotosPickerItem) async {
        do {
            guard let data = try await item.loadTransferable(type: Data.self) else { return }
            let jpeg = UIImage(data: data)?.jpegData(compressionQuality: 0.82) ?? data
            let url = try await APIClient.shared.uploadImage(data: jpeg, filename: "fault.jpg")
            imageURLs = [url]
        } catch {
            app.showToast("图片上传失败，可继续提交")
        }
    }

    private func submit() {
        guard let carId = selectedCarId else { return }
        let desc = descriptionText.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !desc.isEmpty else { return }
        isSubmitting = true
        Task {
            do {
                _ = try await APIClient.shared.submitFaultReport(
                    carId: carId,
                    faultType: faultType,
                    description: desc,
                    images: imageURLs.isEmpty ? nil : imageURLs,
                    locationText: locationText.isEmpty ? nil : locationText
                )
                app.showToast("申报成功")
                descriptionText = ""
                locationText = ""
                imageURLs = []
                photoItem = nil
                await reload()
            } catch {
                app.showToast(error.localizedDescription)
            }
            isSubmitting = false
        }
    }
}