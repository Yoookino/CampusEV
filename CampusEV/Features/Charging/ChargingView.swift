import SwiftUI

struct ChargingView: View {
    @EnvironmentObject private var app: AppState

    @State private var mapStation: ChargingStation?
    @State private var showSwap = false

    private var mapMarkers: [AMapStationMarker] {
        app.stations.compactMap { station in
            guard let (lat, lon) = station.coordinate else { return nil }
            return AMapStationMarker(id: station.id, name: station.name, longitude: lon, latitude: lat)
        }
    }

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    mapCard
                    swapHint

                    if let order = app.activeOrder {
                        ActiveChargingCard(order: order)
                    } else if app.demoSession != nil {
                        DemoChargingCard()
                    }

                    if let pending = app.pendingOrders.first {
                        PendingChargingCard(order: pending)
                    }

                    stationSection
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 28)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("充电服务")
            .navigationBarTitleDisplayMode(.large)
            .refreshable {
                await app.loadStations()
                await app.loadPiles()
                await app.refreshOrders()
            }
            .task {
                #if DEBUG
                if ProcessInfo.processInfo.environment["CAMPUS_OPEN"] == "station" {
                    if app.stations.isEmpty { await app.loadStations() }
                    if mapStation == nil { mapStation = app.stations.first }
                }
                #endif
            }
            .sheet(isPresented: $showSwap) {
                SwapView()
                    .environmentObject(app)
            }
            .sheet(item: $mapStation) { station in
                NavigationStack {
                    StationDetailView(station: station)
                        .environmentObject(app)
                }
            }
        }
    }

    // MARK: - Map

    private var mapCard: some View {
        ZStack(alignment: .bottomLeading) {
            let center = app.campusCoordinate
            AMapView(
                centerLat: center.latitude,
                centerLon: center.longitude,
                stations: mapMarkers
            ) { stationId in
                if let station = app.stations.first(where: { $0.id == stationId }) {
                    mapStation = station
                }
            }

            HStack(spacing: 6) {
                Image(systemName: "mappin.circle.fill")
                Text("\(app.stations.count) 个站点")
            }
            .font(.system(size: 11, weight: .semibold))
            .foregroundStyle(Theme.deep)
            .padding(.horizontal, 12)
            .padding(.vertical, 7)
            .background(.white.opacity(0.92))
            .clipShape(Capsule())
            .padding(14)
        }
        .frame(height: 260)
        .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 24, style: .continuous)
                .stroke(Theme.line, lineWidth: 1)
        )
    }

    private var swapHint: some View {
        Button {
            showSwap = true
        } label: {
            HStack {
                Image(systemName: "battery.100.bolt")
                    .foregroundStyle(Theme.green)
                VStack(alignment: .leading, spacing: 2) {
                    Text("低电量可去换电柜")
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(Theme.ink)
                    Text(app.dispatch?.rainy == true ? "雨天建议优先换电，不必长时间露天充电" : "月租车辆换电免费，扫码/私人车 2 元")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.sub)
                }
                Spacer()
                Image(systemName: "chevron.right")
                    .foregroundStyle(Theme.sub)
            }
            .card(padding: 14)
        }
        .buttonStyle(.plain)
    }

    // MARK: - Stations

    private var stationSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "全部站点")

            if app.stations.isEmpty {
                EmptyStateView(icon: "mappin.slash", title: "暂无站点", subtitle: "下拉刷新重试")
                    .card()
            } else {
                VStack(spacing: 10) {
                    ForEach(app.stations) { station in
                        NavigationLink {
                            StationDetailView(station: station)
                        } label: {
                            stationRow(station)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
    }

    private func stationRow(_ station: ChargingStation) -> some View {
        HStack(spacing: 14) {
            CarImageView(path: station.picPath, height: 50, corner: 14)
                .frame(width: 50)

            VStack(alignment: .leading, spacing: 5) {
                Text(station.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(1)
                Text(station.chargingStationAddr ?? "—")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
                    .lineLimit(1)
                HStack(spacing: 8) {
                    Text("空闲 \(station.freeCount)/\(station.piles.count)")
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(Theme.green)
                    Text(String(format: "¥%.2f/kWh", station.electricityPrice ?? 0))
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.sub)
                    if station.covered == true {
                        Text("有雨棚")
                            .font(.system(size: 10, weight: .medium))
                            .foregroundStyle(Theme.blue)
                    }
                    if let idle = station.idleCount {
                        Text("空闲车 \(idle)")
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.sub)
                    }
                }
            }

            Spacer(minLength: 0)

            VStack(alignment: .trailing, spacing: 4) {
                Text(app.distanceText(to: station))
                    .font(.system(size: 12, weight: .semibold, design: .rounded))
                    .foregroundStyle(Theme.ink)
                Image(systemName: "chevron.right")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.sub.opacity(0.5))
            }
        }
        .card(padding: 12)
    }
}

// MARK: - 站点详情

struct StationDetailView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    let station: ChargingStation

    @State private var selectedPile: ChargingPile?
    @State private var selectedCarId: Int?
    @State private var isStarting = false
    @State private var errorText: String?
    @State private var showDemoOffer = false

    /// 充电只可选本人私人车辆和仍在租期内的月租车辆。扫码骑行车、月卡车不进入列表。
    private var carOptions: [BsCar] {
        app.myVehicles.compactMap { item in
            guard let car = item.asCampusCar else { return nil }
            if let campusId = app.campusId, let carCampus = car.campusId, carCampus != campusId { return nil }
            if item.isRent || item.rentedByMe == true { return car }
            if item.kind == "private" || item.plateNature == 2 { return car }
            return nil
        }
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                headerCard
                carSection
                pileSection
                if let errorText {
                    Text(errorText)
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.red)
                        .frame(maxWidth: .infinity, alignment: .leading)
                }
                startButton
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 30)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("站点详情")
        .navigationBarTitleDisplayMode(.inline)
        .task {
            await app.loadMyVehicles()
            if selectedCarId == nil || !carOptions.contains(where: { $0.carId == selectedCarId }) {
                selectedCarId = carOptions.first?.carId
            }
        }
        .alert("服务器暂不可用", isPresented: $showDemoOffer) {
            Button("本地演示") { startDemo() }
            Button("取消", role: .cancel) {}
        } message: {
            Text("\(errorText ?? "下单通道异常")\n\n可用本地演示模式体验完整流程（不会写入服务器）。")
        }
    }

    private var headerCard: some View {
        VStack(alignment: .leading, spacing: 12) {
            CarImageView(path: station.picPath, height: 168, corner: 18)

            HStack(alignment: .top) {
                VStack(alignment: .leading, spacing: 6) {
                    Text(station.name)
                        .font(.system(size: 21, weight: .heavy))
                        .foregroundStyle(Theme.ink)
                    Text(station.chargingStationAddr ?? "—")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.sub)
                }
                Spacer()
                StatusChip(text: "空闲 \(station.freeCount)", color: station.freeCount > 0 ? Theme.green : Theme.red)
            }

            HStack(spacing: 18) {
                info("距离", app.distanceText(to: station))
                info("电价", String(format: "¥%.2f/kWh", station.electricityPrice ?? 0))
                info("桩数", "\(station.piles.count)")
            }
        }
        .card(padding: 18)
    }

    private func info(_ title: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 3) {
            Text(title)
                .font(.system(size: 10))
                .foregroundStyle(Theme.sub)
            Text(value)
                .font(.system(size: 14, weight: .bold, design: .rounded))
                .foregroundStyle(Theme.ink)
        }
    }

    private var pileSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "选择充电桩（共 \(station.piles.count) 个）")

            LazyVGrid(columns: Array(repeating: GridItem(.flexible(), spacing: 10), count: 3), spacing: 10) {
                ForEach(visiblePiles) { pile in
                    pileCell(pile)
                }
            }
            .card()

            if station.piles.count > visiblePiles.count {
                Text("站点桩位较多，按空闲优先展示前 \(visiblePiles.count) 个")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.sub)
            }

            if station.freeCount == 0 {
                Text("当前站点暂无空闲桩，仍可选择桩位尝试下单；若后端通道异常，可在提示中选择本地演示。")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.orange)
                    .lineSpacing(2)
            }
        }
    }

    private var visiblePiles: [ChargingPile] {
        let sorted = station.piles.sorted { rank($0) < rank($1) }
        return Array(sorted.prefix(36))
    }

    private func rank(_ pile: ChargingPile) -> Int {
        switch pile.chargingPileState {
        case 3: return 0
        case 5: return 1
        case 2: return 2
        default: return 3
        }
    }

    private func pileCell(_ pile: ChargingPile) -> some View {
        let color = StatusColor.pile(pile.chargingPileState)
        let selected = selectedPile?.id == pile.id

        return Button {
            guard pile.isFree else { return }
            selectedPile = pile
        } label: {
            VStack(spacing: 6) {
                Image(systemName: pile.isFree ? "bolt.fill" : "bolt.slash.fill")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(color)
                Text(pile.name)
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(1)
                    .minimumScaleFactor(0.7)
                Text(pile.stateText)
                    .font(.system(size: 9))
                    .foregroundStyle(color)
                Text(pile.powerText)
                    .font(.system(size: 9, weight: .medium))
                    .foregroundStyle(Theme.sub)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 12)
            .background(selected ? color.opacity(0.14) : Theme.bg)
            .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .stroke(selected ? color : Color.clear, lineWidth: 1.5)
            )
        }
        .buttonStyle(.plain)
        .opacity(pile.chargingPileState == 1 ? 0.55 : 1)
    }

    private var carSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "选择车辆")

            if carOptions.isEmpty {
                EmptyStateView(icon: "bicycle", title: "暂无可充电车辆", subtitle: "仅私人车辆和月租车辆可以充电。扫码用户、月卡用户不能选择车辆")
                    .card()
            } else {
                VStack(spacing: 8) {
                    ForEach(carOptions) { car in
                        Button {
                            selectedCarId = car.carId
                        } label: {
                            HStack(spacing: 10) {
                                Image(systemName: "bolt.car.fill")
                                    .foregroundStyle(Theme.green)
                                VStack(alignment: .leading, spacing: 2) {
                                    Text(chargeCarLabel(car))
                                        .font(.system(size: 14, weight: .semibold))
                                        .foregroundStyle(Theme.ink)
                                        .lineLimit(1)
                                    Text(car.rentedByMe == true || car.plateNature == 1 ? "月租车辆" : "私人车辆")
                                        .font(.system(size: 11))
                                        .foregroundStyle(Theme.sub)
                                }
                                Spacer()
                                Image(systemName: selectedCarId == car.carId ? "checkmark.circle.fill" : "circle")
                                    .foregroundStyle(selectedCarId == car.carId ? Theme.green : Theme.sub)
                            }
                            .padding(.vertical, 4)
                        }
                        .buttonStyle(.plain)
                    }
                }
                .card(padding: 14)
            }
        }
    }

    private var startButton: some View {
        Button {
            start()
        } label: {
            HStack(spacing: 8) {
                if isStarting {
                    ProgressView().tint(.white)
                } else {
                    Image(systemName: "bolt.fill")
                    Text(selectedPile == nil ? "请选择充电桩" : "开始充电")
                }
            }
        }
        .buttonStyle(PrimaryButtonStyle(enabled: selectedPile?.isFree == true && selectedCarId != nil && !isStarting))
        .disabled(selectedPile?.isFree != true || selectedCarId == nil || isStarting)
    }

    private func chargeCarLabel(_ car: BsCar) -> String {
        let renting = car.rentedByMe == true || app.myVehicles.contains { $0.carId == car.carId && $0.isRent }
        let kind = renting ? "月租" : "私人"
        return "\(kind) · \(car.title) \(car.licenseTag ?? "")"
    }

    private func start() {
        guard let pile = selectedPile,
              let carId = selectedCarId,
              let car = carOptions.first(where: { $0.carId == carId }) else { return }

        errorText = nil
        isStarting = true
        Task {
            do {
                try await app.startCharging(station: station, pile: pile, car: car)
                dismiss()
            } catch {
                errorText = error.localizedDescription
                if case APIError.network = error {
                    showDemoOffer = true
                } else if case APIError.decoding = error {
                    showDemoOffer = true
                }
            }
            isStarting = false
        }
    }

    private func startDemo() {
        guard let pile = selectedPile,
              let carId = selectedCarId,
              let car = carOptions.first(where: { $0.carId == carId }) else { return }
        app.startDemoSession(station: station, pile: pile, car: car)
        dismiss()
    }
}

struct PendingChargingCard: View {
    @EnvironmentObject private var app: AppState
    let order: ChargingOrder
    @State private var paying = false

    var body: some View {
        VStack(alignment: .leading, spacing: 10) {
            Text("待支付充电订单")
                .font(.system(size: 16, weight: .bold))
                .foregroundStyle(Theme.ink)
            Text("\(order.licenseTag ?? "车辆") · \(order.energyText) · ¥\(String(format: "%.2f", order.amount))")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
            Button {
                paying = true
                Task {
                    do {
                        try await app.pay(order: order)
                    } catch {
                        app.showToast(error.localizedDescription)
                    }
                    paying = false
                }
            } label: {
                Text(paying ? "支付中" : "去支付")
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !paying))
            .disabled(paying)
        }
        .card(padding: 14)
    }
}

// MARK: - 演示会话卡片

struct DemoChargingCard: View {
    @EnvironmentObject private var app: AppState
    @State private var now = Date()

    var body: some View {
        if let session = app.demoSession {
            let elapsed = now.timeIntervalSince(session.startDate) / 60
            let energy = session.energy
            let amount = energy * 1.4

            VStack(alignment: .leading, spacing: 16) {
                HStack {
                    HStack(spacing: 8) {
                        PulsingDot()
                        Text("演示充电中")
                            .font(.system(size: 17, weight: .bold))
                            .foregroundStyle(Theme.deep)
                    }
                    Spacer()
                    Text("未连接服务器")
                        .font(.system(size: 10, weight: .semibold))
                        .foregroundStyle(Theme.deep)
                        .padding(.horizontal, 8)
                        .padding(.vertical, 4)
                        .background(.white.opacity(0.6))
                        .clipShape(Capsule())
                }

                Text("\(session.stationName) · \(session.pileName)")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(Theme.deep.opacity(0.65))

                HStack(spacing: 0) {
                    demoMetric(String(format: "%.2f", energy), "已充电量 kWh")
                    demoMetric(DurationText.clock(minutes: elapsed), "充电时长")
                    demoMetric(String(format: "¥%.2f", amount), "预估费用")
                }

                Button {
                    app.stopDemoSession()
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "stop.circle.fill")
                        Text("结束演示充电")
                    }
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
                    .background(Theme.deep)
                    .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
                }
            }
            .padding(20)
            .background(Theme.mint)
            .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 24, style: .continuous)
                    .stroke(Theme.green.opacity(0.3), lineWidth: 1)
            )
            .task {
                while !Task.isCancelled {
                    now = Date()
                    try? await Task.sleep(nanoseconds: 1_000_000_000)
                }
            }
        }
    }

    private func demoMetric(_ value: String, _ label: String) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(value)
                .font(.system(size: 19, weight: .heavy, design: .rounded))
                .foregroundStyle(Theme.deep)
                .lineLimit(1)
                .minimumScaleFactor(0.6)
            Text(label)
                .font(.system(size: 10))
                .foregroundStyle(Theme.deep.opacity(0.55))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - 进行中的充电

struct ActiveChargingCard: View {
    @EnvironmentObject private var app: AppState
    let order: ChargingOrder

    @State private var realtime: RealtimeCharging?
    @State private var isStopping = false
    @State private var showConfirm = false
    @State private var showWallet = false

    private var energy: Double { realtime?.chargedQuantity ?? order.chargedQuantity ?? 0 }
    private var minutes: Double { realtime?.chargingDuration ?? order.chargingDuration ?? 0 }
    private var remain: Double { realtime?.estimatedRemainingDuration ?? order.estimatedRemainingDuration ?? 0 }

    var body: some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                HStack(spacing: 8) {
                    PulsingDot()
                    Text("充电中")
                        .font(.system(size: 17, weight: .bold))
                        .foregroundStyle(.white)
                }
                Spacer()
                Text(order.chargingPileName ?? "充电桩")
                    .font(.system(size: 12, weight: .medium))
                    .foregroundStyle(.white.opacity(0.75))
            }

            Text(order.chargingStationName ?? "充电站")
                .font(.system(size: 12))
                .foregroundStyle(.white.opacity(0.6))

            if realtime?.powerCut == true {
                VStack(alignment: .leading, spacing: 8) {
                    Text("余额不足，已断电，请充值")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.red)
                    Button("去充值") { showWallet = true }
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.deep)
                        .padding(.horizontal, 12)
                        .padding(.vertical, 6)
                        .background(.white)
                        .clipShape(Capsule())
                }
                .padding(10)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Color.white.opacity(0.92))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }

            HStack(spacing: 0) {
                liveMetric(String(format: "%.2f", energy), "已充电量 kWh")
                liveMetric(DurationText.clock(minutes: minutes), "充电时长")
                liveMetric(String(format: "%.0f", remain), "预计剩余 min")
            }

            Button {
                showConfirm = true
            } label: {
                HStack(spacing: 6) {
                    if isStopping {
                        ProgressView().tint(Theme.deep)
                    } else {
                        Image(systemName: "stop.circle.fill")
                        Text("结束充电")
                    }
                }
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.deep)
                .frame(maxWidth: .infinity)
                .frame(height: 44)
                .background(.white)
                .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
            }
        }
        .padding(20)
        .background(Theme.gradGreen)
        .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
        .confirmationDialog("确定结束本次充电？", isPresented: $showConfirm, titleVisibility: .visible) {
            Button("结束充电", role: .destructive) { stop() }
            Button("继续充电", role: .cancel) {}
        }
        .sheet(isPresented: $showWallet) {
            NavigationStack { WalletView().environmentObject(app) }
        }
        .task(id: order.id) {
            while !Task.isCancelled {
                if let carId = order.carId {
                    realtime = try? await APIClient.shared.realtime(carId: carId)
                }
                try? await Task.sleep(nanoseconds: 5_000_000_000)
            }
        }
    }

    private func liveMetric(_ value: String, _ label: String) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(value)
                .font(.system(size: 20, weight: .heavy, design: .rounded))
                .foregroundStyle(.white)
                .lineLimit(1)
                .minimumScaleFactor(0.7)
            Text(label)
                .font(.system(size: 10))
                .foregroundStyle(.white.opacity(0.65))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    private func stop() {
        isStopping = true
        Task {
            do {
                try await app.stopCharging(order: order)
            } catch {
                app.showToast(error.localizedDescription)
            }
            isStopping = false
        }
    }
}

struct PulsingDot: View {
    @State private var animating = false

    var body: some View {
        Circle()
            .fill(.white)
            .frame(width: 8, height: 8)
            .overlay(
                Circle()
                    .stroke(.white.opacity(0.6), lineWidth: 1)
                    .scaleEffect(animating ? 2.4 : 1)
                    .opacity(animating ? 0 : 1)
            )
            .onAppear {
                withAnimation(.easeOut(duration: 1.2).repeatForever(autoreverses: false)) {
                    animating = true
                }
            }
    }
}
