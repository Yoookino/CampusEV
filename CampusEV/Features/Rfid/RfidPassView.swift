import SwiftUI

struct RfidPassView: View {
    @EnvironmentObject private var app: AppState

    @State private var passes: [RfidPass] = []
    @State private var vehicles: [PrivateVehicle] = []
    @State private var showApply = false
    @State private var showAddVehicle = false
    @State private var applyNo = ""
    @State private var applyRemark = ""
    @State private var logsPassId: Int?
    @State private var logs: [RfidAccessLog] = []
    @State private var pollTask: Task<Void, Never>?

    @State private var selectedPassId = 0
    @State private var plateCity = "福州"
    @State private var plateNo = ""
    @State private var brand = ""
    @State private var model = ""
    @State private var color = ""
    @State private var vin = ""

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 18) {
                passesSection
                vehiclesSection
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("校园通行证")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await reload()
            startPolling()
        }
        .onDisappear { pollTask?.cancel() }
        .refreshable { await reload() }
        .sheet(isPresented: $showApply) { applySheet }
        .sheet(isPresented: $showAddVehicle) { addVehicleSheet }
        .sheet(isPresented: Binding(
            get: { logsPassId != nil },
            set: { if !$0 { logsPassId = nil } }
        )) { logsSheet }
    }

    private var passesSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "我的通行证")
            if passes.isEmpty {
                EmptyStateView(icon: "wave.3.right", title: "暂无通行证")
                    .card()
            } else {
                ForEach(passes) { pass in
                    passCard(pass)
                }
            }
            Button {
                showApply = true
            } label: {
                Text("申请通行证")
                    .font(.system(size: 14, weight: .semibold))
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
            }
            .buttonStyle(PrimaryButtonStyle())
        }
    }

    private func passCard(_ pass: RfidPass) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text(pass.passNo ?? "—")
                    .font(.system(size: 16, weight: .bold, design: .monospaced))
                Spacer()
                StatusChip(text: pass.statusLabel ?? "—", color: rfidColor(pass.status))
            }
            if let plate = pass.boundPlate, !plate.isEmpty {
                Text("绑定车辆：\(plate)")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
            }
            HStack(spacing: 8) {
                if pass.status == 1 {
                    actionBtn("挂失") { Task { try? await APIClient.shared.rfidPassLost(id: pass.id); await reload() } }
                }
                if pass.status == 2 {
                    actionBtn("解挂") { Task { try? await APIClient.shared.rfidPassUnlost(id: pass.id); await reload() } }
                }
                if pass.status == 1 || pass.status == 2 {
                    actionBtn("注销", destructive: true) {
                        Task { try? await APIClient.shared.rfidPassCancel(id: pass.id); await reload() }
                    }
                }
                actionBtn("进出记录") { Task { await loadLogs(pass.id) } }
            }
        }
        .card(padding: 14)
    }

    private var vehiclesSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "我的私人车")
            if vehicles.isEmpty {
                EmptyStateView(icon: "car.fill", title: "暂无私人车")
                    .card()
            } else {
                ForEach(vehicles) { v in
                    vehicleRow(v)
                }
            }
            Button {
                if availablePasses.isEmpty {
                    app.showToast("请先申请生效且未绑定的通行证")
                } else {
                    selectedPassId = availablePasses[0].id
                    showAddVehicle = true
                }
            } label: {
                Text("添加私人车")
                    .font(.system(size: 14, weight: .semibold))
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !availablePasses.isEmpty))
        }
    }

    private var availablePasses: [RfidPass] {
        passes.filter { $0.status == 1 && ($0.boundVehicleId == nil) }
    }

    private func vehicleRow(_ v: PrivateVehicle) -> some View {
        HStack(spacing: 12) {
            VStack(alignment: .leading, spacing: 6) {
                PlateView(
                    plate: "\(v.plateCity ?? "福州")·\(v.plateNo ?? "")",
                    nature: 2,
                    compact: true
                )
                Text([v.brand, v.model].compactMap { $0 }.joined(separator: " "))
                    .font(.system(size: 13, weight: .medium))
                Text("通行证 \(v.rfidPassNo ?? "—")")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
            }
            Spacer()
            Button(role: .destructive) {
                Task {
                    try? await APIClient.shared.deletePrivateVehicle(id: v.id)
                    await reload()
                }
            } label: {
                Image(systemName: "trash")
            }
        }
        .card(padding: 12)
    }

    private var applySheet: some View {
        NavigationStack {
            Form {
                TextField("RFID 卡号", text: $applyNo)
                    .textInputAutocapitalization(.characters)
                TextField("备注", text: $applyRemark)
            }
            .navigationTitle("申请通行证")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { showApply = false }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("提交") {
                        Task {
                            do {
                                try await APIClient.shared.applyRfidPass(passNo: applyNo, remark: applyRemark)
                                showApply = false
                                applyNo = ""
                                await reload()
                                startPolling()
                                app.showToast("已提交申请")
                            } catch {
                                app.showToast(error.localizedDescription)
                            }
                        }
                    }
                }
            }
        }
        .presentationDetents([.medium])
    }

    private var addVehicleSheet: some View {
        NavigationStack {
            Form {
                Picker("通行证", selection: $selectedPassId) {
                    ForEach(availablePasses) { p in
                        Text(p.passNo ?? "").tag(p.id)
                    }
                }
                TextField("车牌城市", text: $plateCity)
                TextField("车牌号（5位）", text: $plateNo)
                TextField("品牌", text: $brand)
                TextField("型号", text: $model)
                TextField("颜色", text: $color)
                TextField("车架号", text: $vin)
            }
            .navigationTitle("添加私人车")
            .toolbar {
                ToolbarItem(placement: .cancellationAction) {
                    Button("取消") { showAddVehicle = false }
                }
                ToolbarItem(placement: .confirmationAction) {
                    Button("保存") {
                        Task {
                            do {
                                try await APIClient.shared.addPrivateVehicle(
                                    rfidPassId: selectedPassId,
                                    plateCity: plateCity,
                                    plateNo: plateNo,
                                    brand: brand,
                                    model: model,
                                    color: color,
                                    vin: vin
                                )
                                showAddVehicle = false
                                await reload()
                                app.showToast("添加成功")
                            } catch {
                                app.showToast(error.localizedDescription)
                            }
                        }
                    }
                }
            }
        }
    }

    private var logsSheet: some View {
        NavigationStack {
            List(logs) { log in
                VStack(alignment: .leading, spacing: 4) {
                    Text(log.gateName ?? "门岗")
                        .font(.system(size: 14, weight: .semibold))
                    Text("\(log.directionLabel ?? "") · \(DateText.short(log.accessTime))")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.sub)
                }
            }
            .navigationTitle("进出记录")
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { logsPassId = nil }
                }
            }
        }
    }

    private func actionBtn(_ title: String, destructive: Bool = false, action: @escaping () -> Void) -> some View {
        Button(title, role: destructive ? .destructive : nil, action: action)
            .font(.system(size: 11, weight: .semibold))
            .padding(.horizontal, 10)
            .padding(.vertical, 6)
            .background(Theme.bg)
            .clipShape(Capsule())
    }

    private func rfidColor(_ status: Int?) -> Color {
        switch status {
        case 1: return Theme.green
        case 0: return Theme.orange
        case 2: return Theme.blue
        default: return Theme.sub
        }
    }

    private func reload() async {
        do {
            passes = try await APIClient.shared.rfidPasses()
            vehicles = try await APIClient.shared.privateVehicles()
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private func startPolling() {
        pollTask?.cancel()
        pollTask = Task {
            while !Task.isCancelled {
                if passes.contains(where: { $0.status == 0 }) {
                    try? await Task.sleep(nanoseconds: 2_000_000_000)
                    await reload()
                } else {
                    break
                }
            }
        }
    }

    private func loadLogs(_ id: Int) async {
        do {
            logs = try await APIClient.shared.rfidPassLogs(id: id)
            logsPassId = id
        } catch {
            app.showToast(error.localizedDescription)
        }
    }
}