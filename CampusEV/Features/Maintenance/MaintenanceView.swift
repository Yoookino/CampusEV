import SwiftUI

struct MaintenanceView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    var presetCar: BsCar? = nil

    @State private var stations: [MaintenanceStation] = []
    @State private var selectedStationId: Int?
    @State private var selectedCarId: Int?
    @State private var customerName = ""
    @State private var phone = ""
    @State private var appointDate = Date().addingTimeInterval(86_400)
    @State private var isLoading = false
    @State private var isSubmitting = false
    @State private var errorText: String?
    @State private var showSuccess = false

    private var carOptions: [BsCar] {
        var list = app.myCars
        if let presetCar, !list.contains(where: { $0.carId == presetCar.carId }) {
            list.insert(presetCar, at: 0)
        }
        if list.isEmpty { list = Array(app.fleet.prefix(30)) }
        return list
    }

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    introCard
                    stationSection
                    carSection
                    contactSection
                    timeSection

                    if let errorText {
                        Text(errorText)
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.red)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }

                    Button {
                        submit()
                    } label: {
                        HStack(spacing: 8) {
                            if isSubmitting {
                                ProgressView().tint(.white)
                            } else {
                                Image(systemName: "checkmark.circle.fill")
                                Text("提交维保预约")
                            }
                        }
                    }
                    .buttonStyle(PrimaryButtonStyle(enabled: canSubmit && !isSubmitting))
                    .disabled(!canSubmit || isSubmitting)
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 28)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("维保预约")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("关闭") { dismiss() }
                        .foregroundStyle(Theme.green)
                }
            }
            .task { await load() }
            .alert("预约已提交", isPresented: $showSuccess) {
                Button("好的") { dismiss() }
            } message: {
                Text("工作人员会尽快与您联系，请保持电话畅通。")
            }
        }
    }

    private var canSubmit: Bool {
        selectedCarId != nil
            && !customerName.trimmingCharacters(in: .whitespaces).isEmpty
            && phone.count >= 6
    }

    private var introCard: some View {
        HStack(spacing: 14) {
            ZStack {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(Theme.mint)
                    .frame(width: 52, height: 52)
                Image(systemName: "wrench.and.screwdriver.fill")
                    .font(.system(size: 21, weight: .semibold))
                    .foregroundStyle(Theme.green)
            }
            VStack(alignment: .leading, spacing: 4) {
                Text("校园车辆维保")
                    .font(.system(size: 16, weight: .bold))
                    .foregroundStyle(Theme.ink)
                Text("常规保养、车辆维修，提前预约免排队")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
            }
            Spacer()
        }
        .card()
    }

    private var stationSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "维保服务站")

            if isLoading {
                LoadingRow(text: "加载服务站")
                    .card()
            } else if stations.isEmpty {
                Text("暂无可用服务站，仍可直接提交预约")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
                    .frame(maxWidth: .infinity, alignment: .leading)
                    .card()
            } else {
                Menu {
                    ForEach(stations) { station in
                        Button(station.serviceStationName ?? "服务站") {
                            selectedStationId = station.id
                        }
                    }
                } label: {
                    HStack {
                        Image(systemName: "building.2.fill")
                            .foregroundStyle(Theme.green)
                        Text(selectedStationName)
                            .font(.system(size: 14, weight: .medium))
                            .foregroundStyle(Theme.ink)
                        Spacer()
                        Image(systemName: "chevron.up.chevron.down")
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.sub)
                    }
                    .card(padding: 14)
                }
            }
        }
    }

    private var selectedStationName: String {
        stations.first { $0.id == selectedStationId }?.serviceStationName ?? "选择服务站"
    }

    private var carSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "预约车辆")
            Menu {
                ForEach(carOptions) { car in
                    Button("\(car.title) \(car.licenseTag ?? "")") {
                        selectedCarId = car.carId
                    }
                }
            } label: {
                HStack {
                    Image(systemName: "bolt.car.fill")
                        .foregroundStyle(Theme.green)
                    Text(selectedCarTitle)
                        .font(.system(size: 14, weight: .medium))
                        .foregroundStyle(Theme.ink)
                    Spacer()
                    Image(systemName: "chevron.up.chevron.down")
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.sub)
                }
                .card(padding: 14)
            }
        }
    }

    private var selectedCarTitle: String {
        guard let selectedCarId, let car = carOptions.first(where: { $0.carId == selectedCarId }) else {
            return "选择车辆"
        }
        return "\(car.title) \(car.licenseTag ?? "")"
    }

    private var contactSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "联系方式")

            VStack(spacing: 10) {
                HStack(spacing: 10) {
                    Image(systemName: "person.fill")
                        .foregroundStyle(Theme.green)
                        .frame(width: 20)
                    TextField("联系人姓名", text: $customerName)
                        .font(.system(size: 14))
                }
                .padding(.horizontal, 14)
                .frame(height: 48)
                .background(Theme.bg)
                .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))

                HStack(spacing: 10) {
                    Image(systemName: "phone.fill")
                        .foregroundStyle(Theme.green)
                        .frame(width: 20)
                    TextField("联系电话", text: $phone)
                        .keyboardType(.phonePad)
                        .font(.system(size: 14))
                }
                .padding(.horizontal, 14)
                .frame(height: 48)
                .background(Theme.bg)
                .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
            }
            .card()
        }
    }

    private var timeSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "预约时间")
            DatePicker(
                "到店时间",
                selection: $appointDate,
                in: Date()...,
                displayedComponents: [.date, .hourAndMinute]
            )
            .font(.system(size: 14))
            .tint(Theme.green)
            .card(padding: 14)
        }
    }

    private func load() async {
        customerName = app.user?.displayName ?? ""
        phone = app.user?.phonenumber ?? ""
        selectedCarId = presetCar?.carId ?? carOptions.first?.carId

        isLoading = true
        defer { isLoading = false }
        do {
            stations = try await APIClient.shared.maintenanceStations()
            if selectedStationId == nil {
                selectedStationId = stations.first?.id
            }
        } catch {
            stations = []
        }
    }

    private func submit() {
        guard let carId = selectedCarId else { return }
        errorText = nil
        isSubmitting = true

        let formatter = DateFormatter()
        formatter.dateFormat = "yyyy-MM-dd HH:mm:ss"
        let time = formatter.string(from: appointDate)
        let stationName = selectedStationName == "选择服务站" ? "校园维保中心" : selectedStationName

        Task {
            do {
                _ = try await APIClient.shared.createAppointment(
                    stationId: selectedStationId,
                    stationName: stationName,
                    carId: carId,
                    customerName: customerName,
                    customerPhone: phone,
                    time: time
                )
                showSuccess = true
            } catch {
                errorText = error.localizedDescription
            }
            isSubmitting = false
        }
    }
}
