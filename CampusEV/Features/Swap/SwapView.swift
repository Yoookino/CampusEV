import SwiftUI

struct SwapView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    @State private var cabinets: [SwapCabinet] = []
    @State private var vehicles: [SwapVehicle] = []
    @State private var records: [SwapRecord] = []
    @State private var selectedCabinetId: Int?
    @State private var selectedCarId: Int?
    @State private var isLoading = true
    @State private var busy = false
    @State private var errorText: String?

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    introCard
                    vehicleSection
                    cabinetSection
                    if let errorText {
                        Text(errorText)
                            .font(.system(size: 12))
                            .foregroundStyle(Theme.red)
                            .frame(maxWidth: .infinity, alignment: .leading)
                    }
                    Button {
                        swap()
                    } label: {
                        HStack(spacing: 8) {
                            if busy { ProgressView().tint(.white) }
                            Image(systemName: "battery.100.bolt")
                            Text("确认换电")
                        }
                    }
                    .buttonStyle(PrimaryButtonStyle(enabled: canSwap && !busy))
                    .disabled(!canSwap || busy)

                    recordsSection
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 28)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("校园换电")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarLeading) {
                    Button("关闭") { dismiss() }
                        .foregroundStyle(Theme.green)
                }
            }
            .task { await load() }
            .refreshable { await load() }
        }
    }

    private var canSwap: Bool { selectedCarId != nil && selectedCabinetId != nil }

    private var introCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("换电柜即时换电")
                .font(.system(size: 18, weight: .bold))
                .foregroundStyle(Theme.ink)
            Text("本人私人车、月租车或当前骑行车辆可换电。月租车辆免费，其他车辆从余额扣 2 元。")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
                .lineSpacing(3)
            if app.dispatch?.rainy == true {
                Text(app.dispatch?.weatherAdvice ?? "雨天建议先换电再出发")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.orange)
            }
        }
        .card(padding: 16)
    }

    private var vehicleSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "选择车辆")
            if isLoading && vehicles.isEmpty {
                LoadingRow(text: "加载可换电车辆").card()
            } else if vehicles.isEmpty {
                EmptyStateView(icon: "bicycle", title: "暂无可换电车辆", subtitle: "月租、私人车或骑行中的车辆会出现在这里")
                    .card()
            } else {
                ForEach(vehicles) { car in
                    Button {
                        selectedCarId = car.carId
                    } label: {
                        HStack {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(car.title)
                                    .font(.system(size: 15, weight: .semibold))
                                    .foregroundStyle(Theme.ink)
                                PlateView(plate: car.licenseTag ?? "", nature: car.plateNature, compact: true)
                                Text("电量 \(car.batterySoc ?? 0)% · \(car.paymentMethod == "RENT" ? "月租免费" : String(format: "换电 ¥%.0f", car.amount ?? 2))")
                                    .font(.system(size: 11))
                                    .foregroundStyle(car.suggestSwap == true ? Theme.orange : Theme.sub)
                            }
                            Spacer()
                            if selectedCarId == car.carId {
                                Image(systemName: "checkmark.circle.fill")
                                    .foregroundStyle(Theme.green)
                            }
                        }
                        .card(padding: 12)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var cabinetSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "选择换电柜")
            if cabinets.isEmpty && !isLoading {
                EmptyStateView(icon: "bolt.slash", title: "本校园暂无换电柜")
                    .card()
            } else {
                ForEach(cabinets) { cabinet in
                    Button {
                        selectedCabinetId = cabinet.id
                    } label: {
                        HStack {
                            VStack(alignment: .leading, spacing: 4) {
                                Text(cabinet.name ?? "换电柜")
                                    .font(.system(size: 15, weight: .semibold))
                                    .foregroundStyle(Theme.ink)
                                Text(cabinet.address ?? "")
                                    .font(.system(size: 11))
                                    .foregroundStyle(Theme.sub)
                                Text("可用满电电池 \(cabinet.readyCount ?? 0) 块")
                                    .font(.system(size: 11, weight: .medium))
                                    .foregroundStyle((cabinet.readyCount ?? 0) > 0 ? Theme.green : Theme.red)
                            }
                            Spacer()
                            if selectedCabinetId == cabinet.id {
                                Image(systemName: "checkmark.circle.fill")
                                    .foregroundStyle(Theme.green)
                            }
                        }
                        .card(padding: 12)
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    private var recordsSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "换电记录")
            if records.isEmpty {
                Text("还没有换电记录")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
                    .card()
            } else {
                ForEach(records.prefix(8)) { item in
                    HStack {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(item.cabinetName ?? "换电柜")
                                .font(.system(size: 13, weight: .semibold))
                            Text("\(item.licenseTag ?? "") · \(DateText.short(item.swapTime))")
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.sub)
                        }
                        Spacer()
                        Text(String(format: "¥%.2f", item.amount ?? 0))
                            .font(.system(size: 13, weight: .bold))
                    }
                    .card(padding: 12)
                }
            }
        }
    }

    private func load() async {
        isLoading = true
        defer { isLoading = false }
        do {
            async let c = APIClient.shared.swapCabinets(campusId: app.campusId)
            async let v = APIClient.shared.swapVehicles()
            async let r = APIClient.shared.swapRecords()
            cabinets = try await c
            vehicles = try await v
            records = try await r
            if selectedCabinetId == nil { selectedCabinetId = cabinets.first(where: { ($0.readyCount ?? 0) > 0 })?.id ?? cabinets.first?.id }
            if selectedCarId == nil { selectedCarId = vehicles.first(where: { $0.suggestSwap == true })?.carId ?? vehicles.first?.carId }
            errorText = nil
        } catch {
            errorText = error.localizedDescription
        }
    }

    private func swap() {
        guard let carId = selectedCarId, let cabinetId = selectedCabinetId else { return }
        busy = true
        errorText = nil
        Task {
            do {
                let result = try await APIClient.shared.executeSwap(carId: carId, cabinetId: cabinetId)
                await app.refreshProfile()
                await app.loadFleet()
                await app.loadMyVehicles()
                await load()
                app.showToast(String(format: "换电成功，当前电量 %d%%", result.batterySoc ?? 0))
            } catch {
                errorText = error.localizedDescription
            }
            busy = false
        }
    }
}
