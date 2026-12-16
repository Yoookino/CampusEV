import Foundation
import Combine
import CoreLocation

@MainActor
final class AppState: ObservableObject {
    @Published var isLoggedIn = false
    @Published var isBootstrapping = false
    @Published var isLoadingFleet = false

    @Published var user: SysUser?
    @Published var roles: [String] = []
    @Published var myCars: [BsCar] = []
    @Published var myVehicles: [MineVehicle] = []
    @Published var fleet: [BsCar] = []
    @Published var fleetTotal = 0
    @Published var stations: [ChargingStation] = []
    @Published var piles: [ChargingPile] = []
    @Published var orders: [ChargingOrder] = []

    @Published var campuses: [Campus] = []
    @Published var campusId: Int?
    @Published var campusName: String = ""
    @Published var creditScore: Int = 100
    @Published var realNameStatus: Int = 0
    @Published var licenseStatus: Int = 0
    @Published var balance: Double = 0
    @Published var hasMonthlyRent: Bool = false
    @Published var monthlyRentVehicleId: Int?
    @Published var dispatch: DispatchOverview?

    @Published var toast: String?
    @Published var lastError: String?
    @Published var demoSession: DemoSession?

    private let api = APIClient.shared
    private var toastTask: Task<Void, Never>?

    init() {
        #if DEBUG
        // 仅调试构建：允许通过环境变量注入 token，便于模拟器截图验证
        if let injected = ProcessInfo.processInfo.environment["CAMPUS_TOKEN"], !injected.isEmpty {
            api.token = injected
            isLoggedIn = true
            if ProcessInfo.processInfo.environment["CAMPUS_DEMO"] == "1" {
                demoSession = DemoSession(
                    stationName: "爱闪充（万科蓝山）充电站",
                    pileName: "1号充电桩",
                    carTitle: "小牛",
                    carId: 1,
                    pilePowerKW: 0.48,
                    startDate: Date().addingTimeInterval(-12 * 60)
                )
            }
            Task { await bootstrap() }
            return
        }
        #endif

        if let saved = TokenStore.token, !saved.isEmpty {
            api.token = saved
            isLoggedIn = true
            Task { await bootstrap() }
        }
    }

    // MARK: - 派生数据

    var activeOrder: ChargingOrder? {
        orders.first { $0.chargingOrdersType == 1 }
    }

    var pendingOrders: [ChargingOrder] {
        orders.filter { $0.chargingOrdersType == 2 }
    }

    var finishedOrders: [ChargingOrder] {
        orders.filter { $0.chargingOrdersType == 3 }
    }

    var totalEnergy: Double {
        orders.compactMap { $0.chargedQuantity }.reduce(0, +)
    }

    var totalSpent: Double {
        orders.compactMap { $0.actualPaymentAmount ?? $0.paymentAmount }.reduce(0, +)
    }

    var displayCar: BsCar? {
        myCars.first ?? fleet.first
    }

    var roleName: String {
        guard let key = roles.first else { return "校园用户" }
        switch key {
        case "common": return "普通用户"
        case "businessman": return "商户"
        case "admin": return "管理员"
        default: return key
        }
    }

    // MARK: - 登录态

    func bootstrap() async {
        guard let token = api.token, !token.isEmpty else { return }
        isBootstrapping = true
        defer { isBootstrapping = false }
        do {
            let info = try await api.userInfo()
            applyUserInfo(info)
            await loadCampuses()
            await refreshProfile()
            await refreshAll()
        } catch {
            if case APIError.unauthorized = error {
                logout()
            } else {
                showToast(error.localizedDescription)
            }
        }
    }

    func login(mobile: String, code: String) async throws {
        let token = try await api.smsLogin(mobile: mobile, code: code)
        api.token = token
        TokenStore.save(token)
        isLoggedIn = true
        await bootstrap()
    }

    func register(
        phone: String,
        password: String,
        captcha: String,
        nickName: String?,
        schoolId: Int,
        campusId: Int
    ) async throws {
        let result = try await api.register(
            phone: phone,
            password: password,
            captcha: captcha,
            nickName: nickName,
            schoolId: schoolId,
            campusId: campusId
        )
        guard let token = result.token, !token.isEmpty else {
            throw APIError.server("注册成功但未返回登录凭证")
        }
        api.token = token
        TokenStore.save(token)
        isLoggedIn = true
        await bootstrap()
    }

    func logout() {
        api.token = nil
        api.clearMapCache()
        TokenStore.clear()
        isLoggedIn = false
        demoSession = nil
        user = nil
        roles = []
        myCars = []
        myVehicles = []
        fleet = []
        stations = []
        piles = []
        orders = []
        campuses = []
        campusId = nil
        campusName = ""
        creditScore = 100
        realNameStatus = 0
        licenseStatus = 0
        balance = 0
        hasMonthlyRent = false
        monthlyRentVehicleId = nil
        dispatch = nil
    }

    func applyUserInfo(_ info: UserInfoResponse) {
        user = info.user
        roles = info.roles ?? []
        if let cars = info.cars {
            myCars = cars.compactMap { $0.car }
        }
        campusId = info.campusId
        campusName = info.campusName ?? ""
        realNameStatus = info.realNameStatus ?? 0
        licenseStatus = info.licenseStatus ?? 0
        creditScore = info.creditScore ?? 100
        balance = info.balance ?? 0
        hasMonthlyRent = info.hasMonthlyRent ?? false
        monthlyRentVehicleId = info.monthlyRentVehicleId
    }

    func loadCampuses() async {
        do {
            campuses = try await api.campuses()
            if let id = campusId,
               let match = campuses.first(where: { $0.id == id }) {
                campusName = match.name
            } else if campusName.isEmpty, let first = campuses.first {
                await switchCampus(first)
            }
        } catch {
            lastError = error.localizedDescription
        }
    }

    func refreshProfile() async {
        do {
            let info = try await api.userInfo()
            applyUserInfo(info)
        } catch {
            if case APIError.unauthorized = error {
                logout()
            }
        }
    }

    func uploadAvatar(_ data: Data) async {
        do {
            let path = try await api.uploadImage(data: data, filename: "avatar.jpg")
            try await api.updateAvatar(path)
            await refreshProfile()
            showToast("头像已更新")
        } catch {
            if case APIError.unauthorized = error {
                logout()
            } else {
                showToast(error.localizedDescription)
            }
        }
    }

    func switchCampus(_ campus: Campus) async {
        do {
            try await api.switchCampus(campusId: campus.id)
            campusId = campus.id
            campusName = campus.name
            async let s: Void = loadStations()
            async let p: Void = loadPiles()
            async let f: Void = loadFleet()
            async let o: Void = loadOrders()
            async let d: Void = loadDispatch()
            _ = await (s, p, f, o, d)
            showToast("已切换到 \(campus.name)")
        } catch {
            showToast(error.localizedDescription)
        }
    }

    var campusCoordinate: (latitude: Double, longitude: Double) {
        if let id = campusId,
           let campus = campuses.first(where: { $0.id == id }),
           let lat = campus.latitude,
           let lon = campus.longitude {
            return (lat, lon)
        }
        return (26.005046, 119.447887)
    }

    // MARK: - 数据加载

    func refreshAll() async {
        async let fleetTask: Void = loadFleet()
        async let stationTask: Void = loadStations()
        async let pileTask: Void = loadPiles()
        async let orderTask: Void = loadOrders()
        async let mineTask: Void = loadMyVehicles()
        async let dispatchTask: Void = loadDispatch()
        _ = await (fleetTask, stationTask, pileTask, orderTask, mineTask, dispatchTask)
    }

    func loadDispatch() async {
        do {
            dispatch = try await api.dispatchOverview(campusId: campusId)
        } catch {
            lastError = error.localizedDescription
        }
    }

    func loadFleet(keyword: String? = nil) async {
        isLoadingFleet = true
        defer { isLoadingFleet = false }
        do {
            let result = try await api.cars(keyword: keyword, campusId: campusId)
            fleet = result.items
            fleetTotal = result.total
        } catch {
            lastError = error.localizedDescription
        }
    }

    func loadMyVehicles() async {
        do {
            myVehicles = try await api.mineVehicles()
            myCars = myVehicles.compactMap(\.asCampusCar)
        } catch {
            lastError = error.localizedDescription
        }
    }

    func loadStations() async {
        do {
            stations = try await api.stations(campusId: campusId)
                .sorted { distance(to: $0) < distance(to: $1) }
        } catch {
            lastError = error.localizedDescription
        }
    }

    func loadPiles() async {
        do {
            piles = try await api.piles(campusId: campusId)
        } catch {
            lastError = error.localizedDescription
        }
    }

    func loadOrders() async {
        do {
            orders = try await api.orders()
        } catch {
            lastError = error.localizedDescription
        }
    }

    func refreshOrders() async {
        await loadOrders()
    }

    // MARK: - 业务动作

    func startCharging(station: ChargingStation, pile: ChargingPile, car: BsCar) async throws {
        try await api.startCharging(
            stationId: station.chargingStationId,
            pileId: pile.chargingPileId,
            carId: car.carId
        )
        await loadOrders()
        showToast("已开始充电，祝一路满电")
    }

    func startDemoSession(station: ChargingStation, pile: ChargingPile, car: BsCar) {
        demoSession = DemoSession(
            stationName: station.name,
            pileName: pile.name,
            carTitle: car.title,
            carId: car.carId,
            pilePowerKW: pile.chargingPileCapacity ?? 0.48,
            startDate: Date()
        )
        showToast("已进入本地演示模式（未写入服务器）")
    }

    func stopDemoSession() {
        demoSession = nil
        showToast("演示充电已结束")
    }

    func stopCharging(order: ChargingOrder) async throws {
        try await api.stopCharging(
            stationId: order.chargingStationId ?? 0,
            pileId: order.chargingPileId ?? 0,
            carId: order.carId ?? 0
        )
        await loadOrders()
        await refreshProfile()
        showToast("已结束充电")
    }

    func pay(order: ChargingOrder) async throws {
        try await api.pay(orderId: order.chargingOrdersId)
        await loadOrders()
        await refreshProfile()
        showToast("支付成功")
    }

    // MARK: - 工具

    func distance(to station: ChargingStation) -> Double {
        guard let (lat, lon) = station.coordinate else { return .greatestFiniteMagnitude }
        let center = campusCoordinate
        let from = CLLocation(latitude: center.latitude, longitude: center.longitude)
        let to = CLLocation(latitude: lat, longitude: lon)
        return from.distance(from: to)
    }

    func distanceText(to station: ChargingStation) -> String {
        let meters = distance(to: station)
        guard meters.isFinite else { return "—" }
        if meters < 1000 { return "\(Int(meters)) m" }
        return String(format: "%.1f km", meters / 1000)
    }

    func showToast(_ message: String) {
        toast = message
        toastTask?.cancel()
        toastTask = Task { [weak self] in
            try? await Task.sleep(nanoseconds: 2_600_000_000)
            guard !Task.isCancelled else { return }
            self?.toast = nil
        }
    }
}
