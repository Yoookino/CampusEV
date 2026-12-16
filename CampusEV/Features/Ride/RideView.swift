import SwiftUI

struct RideView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    @State private var active: ActiveRide?
    @State private var nearby: [NearbyVehicle] = []
    @State private var orders: [RideOrder] = []
    @State private var selectedCarId: Int?
    @State private var selectedStationId: Int?
    @State private var isLoading = true
    @State private var busy = false
    @State private var errorText: String?
    @State private var rideLimit: RideLimit?
    @State private var showRealName = false
    @State private var showCredit = false
    @State private var showWallet = false
    @State private var cancelRideId: Int?
    @State private var showCancelConfirm = false
    @State private var scanHint: String?
    @State private var scanning = false
    @State private var pendingBrakeRideId: Int?
    @State private var brakeScore = 5
    @State private var showBrakeRating = false

    private var canRide: Bool {
        app.realNameStatus == 2 && app.creditScore >= 40
    }

    private var pendingOrders: [RideOrder] {
        orders.filter { $0.status == 2 }
    }

    private var stationName: String {
        app.stations.first { $0.id == selectedStationId }?.name
            ?? app.stations.first?.name
            ?? "选择站点"
    }

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    speedLimitBar
                    if rideLimit?.rainy == true {
                        rainDispatchCard
                    }
                    if app.realNameStatus != 2 {
                        gateCard(
                            title: "需先完成实名认证才可使用车辆",
                            color: Theme.orange,
                            actionTitle: "去实名认证"
                        ) { showRealName = true }
                    } else if app.creditScore < 40 {
                        gateCard(
                            title: "信用分低于 40，骑行功能已禁用（充电、维保仍可使用），完成学习可恢复",
                            color: Theme.red,
                            actionTitle: "去学习"
                        ) { showCredit = true }
                    }
                    if let active {
                        activeCard(active)
                    } else if canRide {
                        pickSection
                    }

                    if !pendingOrders.isEmpty {
                        pendingSection
                    }
                    historySection
                }
                .padding(.horizontal, 18)
                .padding(.top, 6)
                .padding(.bottom, 30)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("扫码用车")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { dismiss() }
                        .foregroundStyle(Theme.green)
                }
            }
            .task { await loadAll() }
            .task {
                while !Task.isCancelled {
                    try? await Task.sleep(nanoseconds: 4_000_000_000)
                    if !Task.isCancelled { await refresh(showLoading: false) }
                }
            }
            .refreshable { await refresh(showLoading: true) }
            .sheet(isPresented: $showRealName) {
                NavigationStack { RealNameView().environmentObject(app) }
            }
            .sheet(isPresented: $showCredit) {
                NavigationStack { CreditView().environmentObject(app) }
            }
            .sheet(isPresented: $showWallet) {
                NavigationStack { WalletView().environmentObject(app) }
            }
            .confirmationDialog(
                "确定取消该待支付订单？取消后车辆将解除锁定。",
                isPresented: $showCancelConfirm,
                titleVisibility: .visible
            ) {
                Button("取消订单", role: .destructive) {
                    if let id = cancelRideId { cancelRide(id) }
                }
                Button("返回", role: .cancel) {}
            }
            .sheet(isPresented: $showBrakeRating) {
                brakeRatingSheet
            }
        }
    }

    private var rainDispatchCard: some View {
        VStack(alignment: .leading, spacing: 8) {
            Text("雨天调度 · \(rideLimit?.weather ?? "降雨")")
                .font(.system(size: 14, weight: .bold))
                .foregroundStyle(Theme.ink)
            Text(rideLimit?.weatherAdvice ?? "雨天请降低车速，优先前往有雨棚站点")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
            if let stations = rideLimit?.dispatchStations {
                ForEach(stations.filter { $0.recommended == true || $0.covered == true }.prefix(3)) { station in
                    Button {
                        selectedStationId = station.stationId
                    } label: {
                        HStack {
                            VStack(alignment: .leading, spacing: 2) {
                                Text(station.name ?? "站点")
                                    .font(.system(size: 13, weight: .semibold))
                                    .foregroundStyle(Theme.ink)
                                Text(station.reason ?? "")
                                    .font(.system(size: 11))
                                    .foregroundStyle(Theme.sub)
                            }
                            Spacer()
                            Text("空闲 \(station.idleCount ?? 0)")
                                .font(.system(size: 11, weight: .medium))
                                .foregroundStyle(Theme.green)
                        }
                    }
                    .buttonStyle(.plain)
                }
            }
        }
        .card(padding: 14)
    }

    private var brakeRatingSheet: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 16) {
                Text("请为本次骑行的刹车性能打分")
                    .font(.system(size: 16, weight: .bold))
                Text("评分会进入车辆健康分，低于预期的刹车会拉低车辆可用性。")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
                HStack(spacing: 10) {
                    ForEach(1...5, id: \.self) { value in
                        Button {
                            brakeScore = value
                        } label: {
                            Image(systemName: value <= brakeScore ? "star.fill" : "star")
                                .font(.system(size: 26))
                                .foregroundStyle(Theme.orange)
                        }
                    }
                }
                Button("提交评分") { submitBrakeRating() }
                    .buttonStyle(PrimaryButtonStyle())
                Spacer()
            }
            .padding(20)
            .navigationTitle("刹车评价")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("稍后") { showBrakeRating = false }
                }
            }
        }
        .presentationDetents([.medium])
    }

    private var speedLimitBar: some View {
        HStack(spacing: 6) {
            Image(systemName: "speedometer")
                .foregroundStyle(Theme.green)
            Text("当前限速 \(rideLimit?.speedLimit ?? active?.speedLimit ?? 25) km/h")
                .font(.system(size: 12, weight: .semibold))
            if let period = rideLimit?.periodName, !period.isEmpty {
                Text("· \(period)")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
            }
            if rideLimit?.rainy == true, let weather = rideLimit?.weatherName ?? rideLimit?.weather {
                Text("· \(weather)")
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.blue)
            }
            Spacer()
        }
        .card(padding: 10)
    }

    private func gateCard(title: String, color: Color, actionTitle: String, action: @escaping () -> Void) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(title)
                .font(.system(size: 12, weight: .medium))
                .foregroundStyle(color)
            Button(actionTitle, action: action)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(.white)
                .padding(.horizontal, 14)
                .padding(.vertical, 8)
                .background(color)
                .clipShape(Capsule())
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .card(padding: 14)
    }

    // MARK: - 扫码选车

    private var pickSection: some View {
        VStack(spacing: 14) {
            stationBar
            scanCard

            VStack(alignment: .leading, spacing: 12) {
                HStack {
                    Text("附近可用车辆")
                        .font(.system(size: 16, weight: .bold))
                        .foregroundStyle(Theme.ink)
                    Spacer()
                    Text("\(nearby.count) 辆")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.green)
                }

                if isLoading && nearby.isEmpty {
                    LoadingRow(text: "寻找可用车辆")
                } else if nearby.isEmpty {
                    EmptyStateView(icon: "bicycle", title: "附近暂无可租车辆", subtitle: "稍后刷新试试")
                } else {
                    LazyVStack(spacing: 8) {
                        ForEach(nearby) { car in
                            nearbyRow(car)
                        }
                    }
                    .frame(maxHeight: 330)
                }
            }
            .card(padding: 14)

            if let errorText {
                Text(errorText)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.red)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }

            Button {
                startRide()
            } label: {
                HStack(spacing: 8) {
                    if busy {
                        ProgressView().tint(.white)
                    } else {
                        Image(systemName: "lock.open.fill")
                        Text(selectedCarId == nil ? "请选择一辆车" : "扫码开锁")
                    }
                }
            }
            .buttonStyle(PrimaryButtonStyle(enabled: selectedCarId != nil && !busy))
            .disabled(selectedCarId == nil || busy)
        }
    }

    private var stationBar: some View {
        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(Theme.mint)
                    .frame(width: 42, height: 42)
                Image(systemName: "mappin.and.ellipse")
                    .font(.system(size: 17, weight: .semibold))
                    .foregroundStyle(Theme.green)
            }

            VStack(alignment: .leading, spacing: 2) {
                Text("当前站点（开锁 / 还车）")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.sub)
                Menu {
                    ForEach(app.stations) { station in
                        Button(station.name) { selectedStationId = station.id }
                    }
                } label: {
                    HStack(spacing: 4) {
                        Text(stationName)
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(Theme.ink)
                            .lineLimit(1)
                        Image(systemName: "chevron.up.chevron.down")
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.sub)
                    }
                }
            }
            Spacer()
        }
        .card(padding: 12)
    }

    private var scanCard: some View {
        VStack(alignment: .leading, spacing: 10) {
            HStack {
                Text("扫描车辆二维码")
                    .font(.system(size: 16, weight: .bold))
                    .foregroundStyle(Theme.ink)
                Spacer()
                if scanning {
                    ProgressView()
                }
            }
            QRScannerView(
                onCode: { code in
                    Task { await handleScan(code) }
                },
                onUnavailable: { message in
                    scanHint = message
                }
            )
            Text(scanHint ?? "也可以直接从下方列表选择车辆开锁")
                .font(.system(size: 11))
                .foregroundStyle(Theme.sub)
        }
        .card(padding: 14)
    }

    private func nearbyRow(_ car: NearbyVehicle) -> some View {
        let selected = selectedCarId == car.carId
        return Button {
            selectedCarId = car.carId
        } label: {
            HStack(spacing: 12) {
                CarImageView(path: car.mainImage, height: 42, corner: 12)
                    .frame(width: 42)

                VStack(alignment: .leading, spacing: 3) {
                    Text(car.title)
                        .font(.system(size: 14, weight: .semibold))
                        .foregroundStyle(Theme.ink)
                    PlateView(plate: car.licenseTag ?? "", nature: car.plateNature, compact: true)
                    if let price = car.monthlyRentPrice {
                        Text(String(format: "月租 ¥%.0f · %@", price, car.conditionLabel ?? ""))
                            .font(.system(size: 10))
                            .foregroundStyle(Theme.sub)
                            .lineLimit(1)
                    }
                    Text("健康 \(car.healthScore ?? 0) · 电量 \(car.batterySoc ?? 0)%")
                        .font(.system(size: 10, weight: .medium))
                        .foregroundStyle(car.suggestSwap == true ? Theme.orange : Theme.green)
                }

                Spacer()

                Image(systemName: selected ? "checkmark.circle.fill" : "circle")
                    .font(.system(size: 19))
                    .foregroundStyle(selected ? Theme.green : Theme.sub.opacity(0.45))
            }
            .padding(10)
            .background(selected ? Theme.green.opacity(0.08) : Theme.bg)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(selected ? Theme.green : Color.clear, lineWidth: 1.2)
            )
        }
        .buttonStyle(.plain)
    }

    // MARK: - 骑行中

    private func activeCard(_ ride: ActiveRide) -> some View {
        VStack(alignment: .leading, spacing: 16) {
            HStack {
                HStack(spacing: 8) {
                    PulsingDot()
                    Text("骑行中")
                        .font(.system(size: 18, weight: .heavy))
                        .foregroundStyle(.white)
                }
                Spacer()
                Text(ride.rideNo ?? "")
                    .font(.system(size: 10, design: .monospaced))
                    .foregroundStyle(.white.opacity(0.65))
                    .lineLimit(1)
            }

            VStack(alignment: .leading, spacing: 6) {
                PlateView(plate: ride.licenseTag ?? "", nature: ride.plateNature, compact: true)
                Text(ride.carName ?? "电动车")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(.white)
                HStack(spacing: 8) {
                    if let fee = ride.feeModeLabel {
                        Text(fee)
                            .font(.system(size: 11, weight: .semibold))
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(.white.opacity(0.2))
                            .clipShape(Capsule())
                    }
                    Text("限速 \(ride.speedLimit ?? rideLimit?.speedLimit ?? 25) km/h")
                        .font(.system(size: 11))
                        .foregroundStyle(.white.opacity(0.8))
                }
                Text("起点：\(ride.startStationName ?? "—")")
                    .font(.system(size: 12))
                    .foregroundStyle(.white.opacity(0.7))
            }

            if ride.powerCut == true {
                VStack(alignment: .leading, spacing: 8) {
                    Text("余额不足，车辆已断电，请充值后结束骑行")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.red.opacity(0.95))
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
                .background(Color.white.opacity(0.9))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            }

            HStack(spacing: 0) {
                liveMetric(DurationText.clock(minutes: ride.durationMin ?? 0), "骑行时长")
                liveMetric(String(format: "%.2f", ride.distanceKm ?? 0), "里程 km")
                liveMetric(String(format: "¥%.2f", ride.amount ?? 0), "当前费用")
            }

            returnStationRow

            Button {
                endRide(ride)
            } label: {
                HStack(spacing: 6) {
                    if busy {
                        ProgressView().tint(Theme.deep)
                    } else {
                        Image(systemName: "parkingsign.circle.fill")
                        Text("还车结算")
                    }
                }
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.deep)
                .frame(maxWidth: .infinity)
                .frame(height: 46)
                .background(.white)
                .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
            }
            .disabled(busy)
        }
        .padding(20)
        .background(Theme.gradGreen)
        .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
    }

    private var returnStationRow: some View {
        HStack(spacing: 8) {
            Image(systemName: "mappin.circle.fill")
                .foregroundStyle(.white)
            Text("还车到")
                .font(.system(size: 12))
                .foregroundStyle(.white.opacity(0.75))
            Menu {
                ForEach(app.stations) { station in
                    Button(station.name) { selectedStationId = station.id }
                }
            } label: {
                HStack(spacing: 4) {
                    Text(stationName)
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(.white)
                    Image(systemName: "chevron.up.chevron.down")
                        .font(.system(size: 9))
                        .foregroundStyle(.white.opacity(0.8))
                }
                .padding(.horizontal, 10)
                .padding(.vertical, 6)
                .background(.white.opacity(0.18))
                .clipShape(Capsule())
            }
        }
    }

    private func liveMetric(_ value: String, _ label: String) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(value)
                .font(.system(size: 21, weight: .heavy, design: .rounded))
                .foregroundStyle(.white)
                .lineLimit(1)
                .minimumScaleFactor(0.6)
            Text(label)
                .font(.system(size: 10))
                .foregroundStyle(.white.opacity(0.65))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    // MARK: - 待支付

    private var pendingSection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "待支付骑行订单")
            ForEach(pendingOrders) { order in
                VStack(alignment: .leading, spacing: 10) {
                    HStack(spacing: 12) {
                        VStack(alignment: .leading, spacing: 4) {
                            Text(order.carName ?? "电动车")
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundStyle(Theme.ink)
                            PlateView(plate: order.licenseTag ?? "", nature: order.plateNature, compact: true)
                            Text("\(order.durationText) · \(order.distanceText)")
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.sub)
                            if let expire = order.lockExpireTime, !expire.isEmpty {
                                Text("车辆已锁定 · 锁定至 \(DateText.short(expire))")
                                    .font(.system(size: 10, weight: .medium))
                                    .foregroundStyle(Theme.orange)
                            } else if order.locked == true {
                                Text("车辆已锁定 · 到期自动取消")
                                    .font(.system(size: 10, weight: .medium))
                                    .foregroundStyle(Theme.orange)
                            }
                        }
                        Spacer()
                        VStack(alignment: .trailing, spacing: 6) {
                            Text(order.amountText)
                                .font(.system(size: 16, weight: .bold, design: .rounded))
                                .foregroundStyle(Theme.ink)
                            Button {
                                payRide(order)
                            } label: {
                                Text("支付")
                                    .font(.system(size: 12, weight: .semibold))
                                    .foregroundStyle(.white)
                                    .padding(.horizontal, 14)
                                    .padding(.vertical, 6)
                                    .background(Theme.green)
                                    .clipShape(Capsule())
                            }
                            .disabled(busy)
                        }
                    }
                    Button {
                        cancelRideId = order.rideId
                        showCancelConfirm = true
                    } label: {
                        Text("取消订单")
                            .font(.system(size: 12, weight: .semibold))
                            .foregroundStyle(Theme.red)
                            .frame(maxWidth: .infinity)
                            .padding(.vertical, 8)
                            .background(Theme.red.opacity(0.08))
                            .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                    }
                    .disabled(busy)
                }
                .card(padding: 14)
            }
        }
    }

    // MARK: - 历史

    private var historySection: some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(title: "我的骑行订单")

            if orders.isEmpty {
                EmptyStateView(icon: "bicycle", title: "还没有骑行记录", subtitle: "扫码开锁，开始第一段骑行")
                    .card()
            } else {
                VStack(spacing: 8) {
                    ForEach(orders.prefix(12)) { order in
                        orderRow(order)
                    }
                }
            }
        }
    }

    private func orderRow(_ order: RideOrder) -> some View {
        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 12, style: .continuous)
                    .fill(StatusColor.ride(order.status).opacity(0.12))
                    .frame(width: 40, height: 40)
                Image(systemName: "bicycle")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(StatusColor.ride(order.status))
            }

            VStack(alignment: .leading, spacing: 3) {
                Text(order.carName ?? "电动车")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(1)
                PlateView(plate: order.licenseTag ?? "", nature: order.plateNature, compact: true)
                if let pay = order.paymentMethodLabel {
                    Text(pay)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.sub)
                }
                Text(DateText.short(order.startTime))
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.sub)
                Text("\(order.durationText) · \(order.distanceText)")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.sub)
            }

            Spacer()

            VStack(alignment: .trailing, spacing: 5) {
                Text(order.amountText)
                    .font(.system(size: 14, weight: .bold, design: .rounded))
                    .foregroundStyle(Theme.ink)
                StatusChip(text: order.statusText, color: StatusColor.ride(order.status))
                if (order.status == 2 || order.status == 3) && order.brakeRated != true {
                    Button("评刹车") {
                        pendingBrakeRideId = order.rideId
                        brakeScore = 5
                        showBrakeRating = true
                    }
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.green)
                }
            }
        }
        .card(padding: 12)
    }

    // MARK: - Actions

    private func loadAll() async {
        if selectedStationId == nil {
            selectedStationId = app.stations.first?.id
        }
        await refresh(showLoading: true)
    }

    private func refresh(showLoading: Bool) async {
        if showLoading { isLoading = true }
        defer { isLoading = false }
        do {
            rideLimit = try await APIClient.shared.rideLimit()
            active = try await APIClient.shared.rideActive()
            let fetched = try await APIClient.shared.rideNearby(
                stationId: selectedStationId,
                campusId: app.campusId
            )
            nearby = fetched
            if let selectedCarId, !fetched.contains(where: { $0.carId == selectedCarId }) {
                self.selectedCarId = nil
            }
            orders = try await APIClient.shared.rideOrders()
            if selectedStationId == nil { selectedStationId = app.stations.first?.id }
        } catch {
            errorText = error.localizedDescription
        }
    }

    private func handleScan(_ code: String) async {
        guard !scanning else { return }
        scanning = true
        defer { scanning = false }
        do {
            let car = try await APIClient.shared.rideScan(code: code)
            if !nearby.contains(where: { $0.carId == car.carId }) {
                nearby.insert(car, at: 0)
            }
            selectedCarId = car.carId
            scanHint = "已识别 \(car.title) · \(car.licenseTag ?? "")"
            errorText = nil
            app.showToast("已识别车辆，可开锁")
        } catch {
            scanHint = error.localizedDescription
            errorText = error.localizedDescription
        }
    }

    private func startRide() {
        guard let carId = selectedCarId,
              let stationId = selectedStationId ?? app.stations.first?.id else { return }
        errorText = nil
        busy = true
        Task {
            do {
                let result = try await APIClient.shared.rideStart(carId: carId, stationId: stationId)
                app.showToast("开锁成功，骑行 \(result.rideNo ?? "")")
                selectedCarId = nil
                await refresh(showLoading: false)
            } catch {
                errorText = error.localizedDescription
            }
            busy = false
        }
    }

    private func endRide(_ ride: ActiveRide) {
        guard let stationId = selectedStationId ?? app.stations.first?.id else { return }
        busy = true
        Task {
            do {
                let result = try await APIClient.shared.rideEnd(rideId: ride.rideId, stationId: stationId)
                if result.paid == false {
                    var msg = "余额不足，订单已转为待支付，请充值后支付"
                    if let expire = result.lockExpireTime, !expire.isEmpty {
                        msg += "（锁定至 \(DateText.short(expire))）"
                    }
                    app.showToast(msg)
                } else {
                    app.showToast(String(format: "还车成功，费用 ¥%.2f", result.amount ?? 0))
                }
                await app.refreshProfile()
                await refresh(showLoading: false)
                if result.needsBrakeRating != false {
                    pendingBrakeRideId = ride.rideId
                    brakeScore = 5
                    showBrakeRating = true
                }
            } catch {
                app.showToast(error.localizedDescription)
            }
            busy = false
        }
    }

    private func submitBrakeRating() {
        guard let rideId = pendingBrakeRideId else {
            showBrakeRating = false
            return
        }
        Task {
            do {
                try await APIClient.shared.rateBrake(rideId: rideId, score: brakeScore)
                app.showToast("刹车评分已计入车辆健康分")
                showBrakeRating = false
                pendingBrakeRideId = nil
                await app.loadFleet()
            } catch {
                app.showToast(error.localizedDescription)
            }
        }
    }

    private func payRide(_ order: RideOrder) {
        busy = true
        Task {
            do {
                try await APIClient.shared.ridePay(rideId: order.rideId)
                app.showToast("支付成功")
                await refresh(showLoading: false)
            } catch {
                app.showToast(error.localizedDescription)
            }
            busy = false
        }
    }

    private func cancelRide(_ rideId: Int) {
        busy = true
        Task {
            do {
                try await APIClient.shared.cancelRideOrder(rideId: rideId)
                app.showToast("订单已取消")
                await refresh(showLoading: false)
            } catch {
                app.showToast(error.localizedDescription)
            }
            busy = false
        }
    }
}
