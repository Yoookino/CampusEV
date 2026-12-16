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
    @State private var showFault = false
    @State private var plans: [MaintenancePlan] = []
    @State private var appointments: [MaintenanceAppointment] = []
    @State private var selectedPlanId: Int?
    @State private var actingId: Int?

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
            Group {
                if app.hasMonthlyRent {
                    bookingForm
                } else {
                    lockedView
                }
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
            .sheet(isPresented: $showFault) {
                FaultReportView(presetCar: presetCar)
                    .environmentObject(app)
            }
            .task(id: app.hasMonthlyRent) {
                if app.hasMonthlyRent {
                    await load()
                }
            }
            .alert("预约已提交", isPresented: $showSuccess) {
                Button("查看进度") {
                    Task { await loadAppointments() }
                }
            } message: {
                Text("请按预约到店。可在下方完成「开始维修 → 维修完成 → 支付」全流程。")
            }
        }
    }

    private var lockedView: some View {
        ScrollView(showsIndicators: false) {
            VStack(alignment: .leading, spacing: 16) {
                VStack(alignment: .leading, spacing: 10) {
                    Label("维保预约 · 月租专享", systemImage: "lock.fill")
                        .font(.system(size: 18, weight: .bold))
                        .foregroundStyle(Theme.ink)
                    Text("普通扫码 / 月卡用户暂不可预约维保，请使用故障申报；月租用户可预约维保。")
                        .font(.system(size: 13))
                        .foregroundStyle(Theme.sub)
                        .lineSpacing(4)
                }
                .card(padding: 18)

                Button {
                    showFault = true
                } label: {
                    HStack {
                        Image(systemName: "exclamationmark.triangle.fill")
                        Text("故障申报")
                    }
                }
                .buttonStyle(PrimaryButtonStyle())

                Button {
                    dismiss()
                    app.showToast("请在车辆详情页选择月租后使用维保预约")
                } label: {
                    HStack {
                        Image(systemName: "calendar.badge.clock")
                        Text("去月租")
                    }
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.deep)
                    .frame(maxWidth: .infinity)
                    .frame(height: 50)
                    .background(Theme.mint)
                    .clipShape(RoundedRectangle(cornerRadius: 15, style: .continuous))
                }
            }
            .padding(.horizontal, 18)
            .padding(.top, 24)
        }
    }

    private var bookingForm: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                introCard
                stationSection
                planSection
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

                appointmentSection
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
    }

    private var selectedPlan: MaintenancePlan? {
        plans.first { $0.id == selectedPlanId } ?? plans.first
    }

    private var planSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "维保方案")
            if plans.isEmpty {
                Text("将按服务站默认方案计价")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
                    .card()
            } else {
                Menu {
                    ForEach(plans) { plan in
                        Button("\(plan.planName ?? "方案") · ¥\(Int(plan.price ?? 0))") {
                            selectedPlanId = plan.id
                        }
                    }
                } label: {
                    HStack {
                        Image(systemName: "list.clipboard.fill")
                            .foregroundStyle(Theme.green)
                        VStack(alignment: .leading, spacing: 2) {
                            Text(selectedPlan?.planName ?? "选择方案")
                                .font(.system(size: 14, weight: .medium))
                                .foregroundStyle(Theme.ink)
                            Text(String(format: "%@ · ¥%.0f", selectedPlan?.maintenanceTypeLabel ?? "维保", selectedPlan?.price ?? 0))
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.sub)
                        }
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

    private var appointmentSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "我的维保进度")
            if appointments.isEmpty {
                Text("暂无预约。提交后可在此开始维修、完成并支付。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
                    .card()
            } else {
                ForEach(appointments) { item in
                    VStack(alignment: .leading, spacing: 8) {
                        HStack {
                            Text(item.appointNo ?? "维保单")
                                .font(.system(size: 13, weight: .semibold))
                            Spacer()
                            StatusChip(text: item.statusText, color: maintColor(item.status))
                        }
                        Text("\(item.stationName ?? "") · \(DateText.short(item.maintenanceTime))")
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.sub)
                        Text(String(format: "费用 ¥%.2f", item.totalPrice ?? 0))
                            .font(.system(size: 12, weight: .medium))
                        HStack(spacing: 8) {
                            if item.status == 0 {
                                actionButton("开始维修", busy: actingId == item.id) {
                                    runMaint(item.id) { try await APIClient.shared.startMaintenance(id: item.id) }
                                }
                                actionButton("取消", busy: actingId == item.id) {
                                    runMaint(item.id) { try await APIClient.shared.cancelMaintenance(id: item.id) }
                                }
                            } else if item.status == 1 {
                                actionButton("维修完成", busy: actingId == item.id) {
                                    runMaint(item.id) { try await APIClient.shared.finishMaintenance(id: item.id) }
                                }
                            } else if item.status == 2 {
                                actionButton("余额支付", busy: actingId == item.id) {
                                    runMaint(item.id) {
                                        _ = try await APIClient.shared.payMaintenance(id: item.id)
                                    }
                                }
                            }
                        }
                    }
                    .card(padding: 12)
                }
            }
        }
    }

    private func maintColor(_ status: Int?) -> Color {
        switch status {
        case 2: return Theme.orange
        case 3: return Theme.green
        case 4: return Theme.sub
        default: return Theme.blue
        }
    }

    private func actionButton(_ title: String, busy: Bool, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            Text(busy ? "处理中" : title)
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(.white)
                .padding(.horizontal, 12)
                .padding(.vertical, 8)
                .background(Theme.green)
                .clipShape(Capsule())
        }
        .disabled(busy)
    }

    private func runMaint(_ id: Int, _ work: @escaping () async throws -> Void) {
        actingId = id
        Task {
            do {
                try await work()
                await app.refreshProfile()
                await app.loadFleet()
                await loadAppointments()
                app.showToast("维保状态已更新")
            } catch {
                errorText = error.localizedDescription
            }
            actingId = nil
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
                            selectedPlanId = nil
                            Task { await loadPlans() }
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
        if app.user == nil { await app.refreshProfile() }
        if app.myCars.isEmpty { await app.loadMyVehicles() }
        if app.fleet.isEmpty { await app.loadFleet() }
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
            await loadPlans()
            await loadAppointments()
        } catch {
            stations = []
        }
    }

    private func loadPlans() async {
        do {
            plans = try await APIClient.shared.maintenancePlans(stationId: selectedStationId)
            if selectedPlanId == nil { selectedPlanId = plans.first?.id }
        } catch {
            plans = []
        }
    }

    private func loadAppointments() async {
        do {
            appointments = try await APIClient.shared.maintenanceAppointments()
        } catch {
            appointments = []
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
                    time: time,
                    planId: selectedPlanId,
                    type: selectedPlan?.maintenanceType ?? 0
                )
                showSuccess = true
                await loadAppointments()
            } catch {
                errorText = error.localizedDescription
            }
            isSubmitting = false
        }
    }
}
