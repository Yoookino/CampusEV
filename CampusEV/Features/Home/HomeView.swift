import SwiftUI

struct HomeView: View {
    @EnvironmentObject private var app: AppState
    @Binding var selection: AppTab

    @State private var showMaintenance = false
    @State private var showRide = false
    @State private var showWallet = false
    @State private var showPass = false
    @State private var showCredit = false
    @State private var showRealName = false
    @State private var showLicense = false
    @State private var showRfid = false

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 18) {
                    header
                    walletCreditBar
                    heroBanner
                    statsRow
                    quickActions
                    if let order = app.activeOrder {
                        activeOrderCard(order)
                    } else if let session = app.demoSession {
                        demoActiveCard(session)
                    }
                    nearbySection
                    featuredSection
                }
                .padding(.horizontal, 18)
                .padding(.top, 6)
                .padding(.bottom, 28)
            }
            .background(Theme.bg.ignoresSafeArea())
            .toolbar(.hidden, for: .navigationBar)
            .refreshable { await app.refreshAll() }
        }
        .sheet(isPresented: $showMaintenance) {
            MaintenanceView()
                .environmentObject(app)
        }
        .sheet(isPresented: $showRide) {
            RideView()
                .environmentObject(app)
        }
        .sheet(isPresented: $showWallet) {
            NavigationStack { WalletView().environmentObject(app) }
        }
        .sheet(isPresented: $showPass) {
            NavigationStack { PassView().environmentObject(app) }
        }
        .sheet(isPresented: $showCredit) {
            NavigationStack { CreditView().environmentObject(app) }
        }
        .sheet(isPresented: $showRealName) {
            NavigationStack { RealNameView().environmentObject(app) }
        }
        .sheet(isPresented: $showLicense) {
            NavigationStack { LicenseView().environmentObject(app) }
        }
        .sheet(isPresented: $showRfid) {
            NavigationStack { RfidPassView().environmentObject(app) }
        }
        .onAppear {
            #if DEBUG
            let env = ProcessInfo.processInfo.environment
            if env["CAMPUS_SHOW_RIDE"] == "1" || env["CAMPUS_OPEN"] == "ride" {
                showRide = true
            }
            switch env["CAMPUS_OPEN"] {
            case "wallet": showWallet = true
            case "pass": showPass = true
            case "credit": showCredit = true
            case "realname": showRealName = true
            case "license": showLicense = true
            case "rfid": showRfid = true
            default: break
            }
            #endif
        }
    }

    // MARK: - Header

    private var header: some View {
        HStack(spacing: 12) {
            ZStack {
                Circle()
                    .fill(Theme.mint)
                    .frame(width: 46, height: 46)
                Text(app.user?.initial ?? "同")
                    .font(.system(size: 18, weight: .bold))
                    .foregroundStyle(Theme.green)
            }

            VStack(alignment: .leading, spacing: 3) {
                Text("\(greeting)，\(app.user?.displayName ?? "同学")")
                    .font(.system(size: 18, weight: .bold))
                    .foregroundStyle(Theme.ink)
                campusPicker
                Text(DateText.short(DateText.nowString()))
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
            }

            Spacer()

            Button {
                selection = .profile
            } label: {
                Image(systemName: "bell.badge")
                    .font(.system(size: 17, weight: .medium))
                    .foregroundStyle(Theme.ink)
                    .frame(width: 40, height: 40)
                    .background(Theme.card)
                    .clipShape(Circle())
            }
        }
    }

    private var campusPicker: some View {
        Menu {
            ForEach(app.campuses) { campus in
                Button(campus.name) {
                    Task { await app.switchCampus(campus) }
                }
            }
        } label: {
            HStack(spacing: 4) {
                Text(app.campusName.isEmpty ? "选择校区" : app.campusName)
                    .font(.system(size: 11, weight: .semibold))
                    .lineLimit(1)
                Image(systemName: "chevron.down")
                    .font(.system(size: 8, weight: .bold))
            }
            .foregroundStyle(Theme.deep)
            .padding(.horizontal, 10)
            .padding(.vertical, 5)
            .background(Theme.mint)
            .clipShape(Capsule())
        }
    }

    private var walletCreditBar: some View {
        HStack(spacing: 10) {
            Button {
                showWallet = true
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "yensign.circle.fill")
                    Text(String(format: "余额 ¥%.0f", app.balance))
                }
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.green)
            }
            Button {
                showCredit = true
            } label: {
                HStack(spacing: 4) {
                    Image(systemName: "shield.lefthalf.filled")
                    Text("信用分 \(app.creditScore)")
                }
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.blue)
            }
            Spacer()
        }
    }

    // MARK: - Hero

    private var heroBanner: some View {
        ZStack(alignment: .leading) {
            RoundedRectangle(cornerRadius: 26, style: .continuous)
                .fill(Theme.gradDeep)

            Circle()
                .fill(Theme.green.opacity(0.35))
                .frame(width: 180, height: 180)
                .blur(radius: 24)
                .offset(x: 220, y: -60)

            Image(systemName: "bolt.car.fill")
                .font(.system(size: 96))
                .foregroundStyle(.white.opacity(0.08))
                .rotationEffect(.degrees(-8))
                .offset(x: 230, y: 26)

            VStack(alignment: .leading, spacing: 12) {
                Text("校园共享出行")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.lime)
                Text("满电出发\n每一程都轻松")
                    .font(.system(size: 24, weight: .heavy))
                    .foregroundStyle(.white)
                    .lineSpacing(3)

                Button {
                    showRide = true
                } label: {
                    HStack(spacing: 6) {
                        Image(systemName: "qrcode.viewfinder")
                        Text("找一辆车")
                    }
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(Theme.deep)
                    .padding(.horizontal, 16)
                    .padding(.vertical, 10)
                    .background(.white)
                    .clipShape(Capsule())
                }
                .padding(.top, 2)
            }
            .padding(22)
        }
        .frame(height: 200)
    }

    // MARK: - Stats

    private var statsRow: some View {
        HStack(spacing: 10) {
            StatTile(
                icon: "bicycle",
                value: "\(app.fleetTotal)",
                label: "校园车辆",
                tint: Theme.green
            )
            StatTile(
                icon: "ev.charger",
                value: "\(app.stations.count)",
                label: "充电站点",
                tint: Theme.blue
            )
            StatTile(
                icon: "bolt.fill",
                value: "\(app.piles.filter { $0.isFree }.count)",
                label: "空闲桩",
                tint: Theme.orange
            )
        }
    }

    // MARK: - Quick actions

    private var quickActions: some View {
        HStack(spacing: 10) {
            quickItem(icon: "qrcode.viewfinder", title: "扫码用车", tint: Theme.green) {
                showRide = true
            }
            quickItem(icon: "bolt.car.fill", title: "充电服务", tint: Theme.blue) {
                selection = .charging
            }
            quickItem(icon: "wrench.and.screwdriver.fill", title: "维保预约", tint: Theme.orange) {
                showMaintenance = true
            }
            quickItem(icon: "list.bullet.rectangle", title: "我的订单", tint: Theme.deep) {
                selection = .orders
            }
        }
    }

    private func quickItem(icon: String, title: String, tint: Color, action: @escaping () -> Void) -> some View {
        Button(action: action) {
            VStack(spacing: 9) {
                Image(systemName: icon)
                    .font(.system(size: 19, weight: .semibold))
                    .foregroundStyle(tint)
                    .frame(width: 46, height: 46)
                    .background(tint.opacity(0.12))
                    .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
                Text(title)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(1)
                    .minimumScaleFactor(0.8)
            }
            .frame(maxWidth: .infinity)
            .padding(.vertical, 12)
            .background(Theme.card)
            .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        }
        .buttonStyle(.plain)
    }

    // MARK: - Active order

    private func activeOrderCard(_ order: ChargingOrder) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack {
                Text("正在充电")
                    .font(.system(size: 20, weight: .heavy))
                    .foregroundStyle(.white)
                Spacer()
                StatusChip(text: order.statusText, color: .white)
            }

            Text("\(order.chargingStationName ?? "充电站") · \(order.chargingPileName ?? "充电桩")")
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(.white.opacity(0.75))

            HStack(spacing: 0) {
                metric("充电量", order.energyText)
                metric("时长", order.durationText)
                metric("金额", String(format: "¥%.2f", order.amount))
            }

            Button {
                selection = .orders
            } label: {
                Text("查看订单详情")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.deep)
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
                    .background(.white)
                    .clipShape(RoundedRectangle(cornerRadius: 13, style: .continuous))
            }
        }
        .padding(20)
        .background(
            LinearGradient(
                colors: [Theme.blue.opacity(0.9), Theme.deep],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
        )
        .clipShape(RoundedRectangle(cornerRadius: 24, style: .continuous))
    }

    private func demoActiveCard(_ session: DemoSession) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                Text("演示充电中")
                    .font(.system(size: 17, weight: .bold))
                    .foregroundStyle(Theme.deep)
                Spacer()
                Text("本地演示")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.deep)
                    .padding(.horizontal, 8)
                    .padding(.vertical, 4)
                    .background(.white.opacity(0.65))
                    .clipShape(Capsule())
            }

            Text("\(session.stationName) · \(session.pileName)")
                .font(.system(size: 12))
                .foregroundStyle(Theme.deep.opacity(0.65))

            HStack(spacing: 0) {
                VStack(alignment: .leading, spacing: 4) {
                    Text(String(format: "%.2f", session.energy))
                        .font(.system(size: 19, weight: .bold, design: .rounded))
                        .foregroundStyle(Theme.deep)
                    Text("已充电量 kWh")
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.deep.opacity(0.55))
                }
                VStack(alignment: .leading, spacing: 4) {
                    Text(session.durationText)
                        .font(.system(size: 19, weight: .bold, design: .rounded))
                        .foregroundStyle(Theme.deep)
                    Text("充电时长")
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.deep.opacity(0.55))
                }
            }

            Button {
                selection = .charging
            } label: {
                Text("查看实时数据")
                    .font(.system(size: 13, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(maxWidth: .infinity)
                    .frame(height: 40)
                    .background(Theme.deep)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            }
        }
        .padding(18)
        .background(Theme.mint)
        .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
        .overlay(
            RoundedRectangle(cornerRadius: 22, style: .continuous)
                .stroke(Theme.green.opacity(0.3), lineWidth: 1)
        )
    }

    private func metric(_ title: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 5) {
            Text(value)
                .font(.system(size: 18, weight: .bold, design: .rounded))
                .foregroundStyle(.white)
            Text(title)
                .font(.system(size: 11))
                .foregroundStyle(.white.opacity(0.6))
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }

    // MARK: - Nearby

    private var nearbySection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "附近充电站", actionTitle: "全部") {
                selection = .charging
            }

            if app.stations.isEmpty {
                EmptyStateView(icon: "mappin.slash", title: "暂无站点数据", subtitle: "下拉刷新试试")
                    .card(padding: 8)
            } else {
                VStack(spacing: 10) {
                    ForEach(Array(app.stations.prefix(3))) { station in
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
            ZStack {
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(Theme.mint)
                    .frame(width: 48, height: 48)
                Image(systemName: "ev.charger.fill")
                    .font(.system(size: 20, weight: .semibold))
                    .foregroundStyle(Theme.green)
            }

            VStack(alignment: .leading, spacing: 4) {
                Text(station.name)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(1)
                Text(station.chargingStationAddr ?? "—")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
                    .lineLimit(1)
            }

            Spacer()

            VStack(alignment: .trailing, spacing: 4) {
                Text(app.distanceText(to: station))
                    .font(.system(size: 13, weight: .semibold, design: .rounded))
                    .foregroundStyle(Theme.green)
                Text("空闲 \(station.freeCount)/\(station.piles.count)")
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.sub)
            }
        }
        .card(padding: 12)
    }

    // MARK: - Featured vehicles

    private var featuredSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "校园车辆", actionTitle: "更多") {
                selection = .vehicles
            }

            if app.fleet.isEmpty {
                EmptyStateView(icon: "bicycle", title: "车辆数据加载中")
                    .card(padding: 8)
            } else {
                ScrollView(.horizontal, showsIndicators: false) {
                    HStack(spacing: 12) {
                        ForEach(Array(app.fleet.prefix(8))) { car in
                            NavigationLink {
                                VehicleDetailView(car: car)
                            } label: {
                                carCard(car)
                            }
                            .buttonStyle(.plain)
                        }
                    }
                }
            }
        }
    }

    private func carCard(_ car: BsCar) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            CarImageView(path: car.mainImage, height: 96, corner: 14)

            Text(car.title)
                .font(.system(size: 14, weight: .semibold))
                .foregroundStyle(Theme.ink)
            PlateView(plate: car.licenseTag ?? "", nature: car.plateNature, compact: true)

            HStack(spacing: 4) {
                Image(systemName: "bolt.fill")
                    .font(.system(size: 9))
                    .foregroundStyle(Theme.green)
                Text(car.rangeText)
                    .font(.system(size: 11, weight: .medium))
                    .foregroundStyle(Theme.green)
            }
        }
        .frame(width: 148, alignment: .leading)
        .padding(10)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
    }

    private var greeting: String {
        switch Calendar.current.component(.hour, from: Date()) {
        case 5..<11: return "早上好"
        case 11..<14: return "中午好"
        case 14..<18: return "下午好"
        default: return "晚上好"
        }
    }
}
