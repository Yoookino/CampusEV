import Foundation

enum APIError: LocalizedError {
    case badURL
    case unauthorized
    case server(String)
    case network(String)
    case decoding

    var errorDescription: String? {
        switch self {
        case .badURL: return "请求地址异常"
        case .unauthorized: return "登录状态已失效，请重新登录"
        case .server(let message): return message
        case .network(let message): return "网络异常：\(message)"
        case .decoding: return "数据解析失败"
        }
    }
}

struct EmptyBody: Decodable {}

final class APIClient {
    static let shared = APIClient()

    var token: String?
    private let decoder = JSONDecoder()
    private var cachedAMap: AMapSecrets?

    func clearMapCache() {
        cachedAMap = nil
    }

    func send<T: Decodable>(
        _ path: String,
        method: String = "GET",
        query: [String: String] = [:],
        json: [String: Any]? = nil,
        extraHeaders: [String: String] = [:]
    ) async throws -> T {
        var urlString = AppConfig.baseURL + path
        if !query.isEmpty {
            let items = query
                .map { key, value in
                    let encoded = value.addingPercentEncoding(withAllowedCharacters: .urlQueryAllowed) ?? value
                    return "\(key)=\(encoded)"
                }
                .sorted()
                .joined(separator: "&")
            urlString += "?" + items
        }
        guard let url = URL(string: urlString) else { throw APIError.badURL }

        var request = URLRequest(url: url)
        request.httpMethod = method
        request.timeoutInterval = 20
        request.setValue("application/json", forHTTPHeaderField: "Accept")
        if let token, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }
        if let json {
            request.setValue("application/json", forHTTPHeaderField: "Content-Type")
            request.httpBody = try JSONSerialization.data(withJSONObject: json)
        }
        for (key, value) in extraHeaders {
            request.setValue(value, forHTTPHeaderField: key)
        }

        let data: Data
        do {
            let (responseData, _) = try await URLSession.shared.data(for: request)
            data = responseData
        } catch {
            throw APIError.network(error.localizedDescription)
        }

        if let object = try? JSONSerialization.jsonObject(with: data) as? [String: Any],
           let code = object["code"] as? Int, code != 200 {
            if code == 401 { throw APIError.unauthorized }
            throw APIError.server((object["msg"] as? String) ?? "请求失败（\(code)）")
        }

        do {
            return try decoder.decode(T.self, from: data)
        } catch {
            throw APIError.decoding
        }
    }
}

extension APIClient {

    // MARK: 登录

    func smsCaptcha(phone: String) async throws -> Int {
        let response: DataIntResponse = try await send("/sms/captcha", query: ["phoneNumber": phone])
        guard let code = response.data else {
            throw APIError.server(response.msg ?? "验证码获取失败")
        }
        return code
    }

    func registerCaptcha(phone: String) async throws -> Int {
        let response: DataIntResponse = try await send(
            "/sms/captchaNoReg",
            query: ["phoneNumber": phone]
        )
        guard let code = response.data else {
            throw APIError.server(response.msg ?? "验证码获取失败")
        }
        return code
    }

    func register(
        phone: String,
        password: String,
        captcha: String,
        nickName: String?,
        schoolId: Int,
        campusId: Int
    ) async throws -> RegisterResult {
        var body: [String: Any] = [
            "phone": phone,
            "password": password,
            "captcha": captcha,
            "schoolId": schoolId,
            "campusId": campusId
        ]
        if let nickName, !nickName.trimmingCharacters(in: .whitespaces).isEmpty {
            body["nickName"] = nickName
        }
        let response: ObjectResponse<RegisterResult> = try await send(
            "/register",
            method: "POST",
            json: body
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "注册失败")
        }
        return result
    }

    func smsLogin(mobile: String, code: String) async throws -> String {
        let response: TokenResponse = try await send(
            "/sms/login",
            method: "POST",
            json: ["mobile": mobile, "smsCode": code]
        )
        guard let token = response.token, !token.isEmpty else {
            throw APIError.server(response.msg ?? "登录失败")
        }
        return token
    }

    func userInfo() async throws -> UserInfoResponse {
        try await send("/getInfo")
    }

    func updateAvatar(_ path: String) async throws {
        struct AvatarResult: Decodable { let avatar: String? }
        let _: ObjectResponse<AvatarResult> = try await send(
            "/user/avatar",
            method: "POST",
            json: ["avatar": path]
        )
    }

    // MARK: 车辆

    func cars(pageNum: Int = 1, pageSize: Int = 100, keyword: String? = nil, campusId: Int? = nil) async throws -> (items: [BsCar], total: Int) {
        var query = ["pageNum": "\(pageNum)", "pageSize": "\(pageSize)"]
        if let keyword, !keyword.isEmpty { query["carName"] = keyword }
        if let campusId { query["campusId"] = "\(campusId)" }
        let response: PageResponse<BsCar> = try await send("/bs-car/car/list", query: query)
        return (response.rows ?? [], response.total ?? 0)
    }

    func mineVehicles() async throws -> [MineVehicle] {
        let response: ListResponse<MineVehicle> = try await send("/vehicle/mine")
        return response.data ?? []
    }

    func rideScan(code: String) async throws -> NearbyVehicle {
        let response: ObjectResponse<NearbyVehicle> = try await send(
            "/ride/scan",
            query: ["code": code]
        )
        guard let car = response.data else {
            throw APIError.server(response.msg ?? "未识别到车辆")
        }
        return car
    }

    // MARK: 充电站 / 充电桩

    func stations(campusId: Int? = nil) async throws -> [ChargingStation] {
        var query: [String: String] = [:]
        if let campusId { query["campusId"] = "\(campusId)" }
        let response: ListResponse<ChargingStation> = try await send("/bs-smart-charger/station/alllist", query: query)
        return response.data ?? []
    }

    func piles(campusId: Int? = nil) async throws -> [ChargingPile] {
        var query: [String: String] = [:]
        if let campusId { query["campusId"] = "\(campusId)" }
        let response: ListResponse<ChargingPile> = try await send("/bs-smart-charger/pile/alllist", query: query)
        return response.data ?? []
    }

    // MARK: 订单

    func orders() async throws -> [ChargingOrder] {
        let response: ListResponse<ChargingOrder> = try await send("/bs-smart-charger/orders/list")
        return response.data ?? []
    }

    func startCharging(stationId: Int, pileId: Int, carId: Int) async throws {
        let _: DataIntResponse = try await send(
            "/bs-smart-charger/orders",
            method: "POST",
            json: [
                "chargingStationId": stationId,
                "chargingPileId": pileId,
                "carId": carId
            ]
        )
    }

    func stopCharging(stationId: Int, pileId: Int, carId: Int) async throws {
        let _: DataIntResponse = try await send(
            "/bs-smart-charger/orders",
            method: "PUT",
            json: [
                "chargingStationId": stationId,
                "chargingPileId": pileId,
                "carId": carId
            ]
        )
    }

    func pay(orderId: Int) async throws {
        let _: DataIntResponse = try await send(
            "/bs-smart-charger/orders/payment",
            method: "PUT",
            json: ["chargingOrdersId": orderId]
        )
    }

    func realtime(carId: Int) async throws -> RealtimeCharging? {
        let response: ObjectResponse<RealtimeCharging> = try await send(
            "/bs-home-charging-station/homeChargingOrders/queryRealTimeChargingData/\(carId)"
        )
        return response.data
    }

    // MARK: 骑行

    func rideNearby(stationId: Int? = nil, campusId: Int? = nil) async throws -> [NearbyVehicle] {
        var query: [String: String] = [:]
        if let stationId { query["stationId"] = "\(stationId)" }
        if let campusId { query["campusId"] = "\(campusId)" }
        let response: ListResponse<NearbyVehicle> = try await send("/ride/nearby", query: query)
        return response.data ?? []
    }

    func rideLimit() async throws -> RideLimit {
        let response: ObjectResponse<RideLimit> = try await send("/ride/limit")
        return response.data ?? RideLimit(
            speedLimit: nil, baseLimit: nil, licenseLimit: nil, creditLimit: nil,
            periodLimit: nil, periodName: nil, weatherLimit: nil, weatherName: nil,
            weather: nil, temperature: nil, rainy: nil, weatherAdvice: nil, dispatchStations: nil
        )
    }

    func rideStart(carId: Int, stationId: Int) async throws -> RideStartResult {
        let response: ObjectResponse<RideStartResult> = try await send(
            "/ride/start",
            method: "POST",
            json: ["carId": carId, "stationId": stationId]
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "开锁失败")
        }
        return result
    }

    func rideActive() async throws -> ActiveRide? {
        let response: ObjectResponse<ActiveRide> = try await send("/ride/active")
        return response.data
    }

    func rideEnd(rideId: Int, stationId: Int) async throws -> RideEndResult {
        let response: ObjectResponse<RideEndResult> = try await send(
            "/ride/end",
            method: "POST",
            json: ["rideId": rideId, "stationId": stationId]
        )
        return response.data ?? RideEndResult(
            rideId: rideId, amount: 0, durationMin: 0, distanceKm: 0,
            paymentMethod: nil, paymentMethodLabel: nil, balance: nil, paid: nil, status: nil,
            lockExpireTime: nil,
            carId: nil,
            needsBrakeRating: nil
        )
    }

    func ridePay(rideId: Int) async throws {
        let _: DataIntResponse = try await send(
            "/ride/pay",
            method: "POST",
            json: ["rideId": rideId]
        )
    }

    func rideOrders() async throws -> [RideOrder] {
        let response: ListResponse<RideOrder> = try await send("/ride/orders")
        return response.data ?? []
    }

    func cancelRideOrder(rideId: Int) async throws {
        let _: DataIntResponse = try await send(
            "/ride/orders/\(rideId)/cancel",
            method: "POST"
        )
    }

    func cancelChargingOrder(orderId: Int) async throws {
        let _: DataIntResponse = try await send(
            "/bs-smart-charger/orders/\(orderId)/cancel",
            method: "POST"
        )
    }

    // MARK: 故障申报

    func faultReports() async throws -> [FaultReport] {
        let response: ListResponse<FaultReport> = try await send("/fault/reports")
        return response.data ?? []
    }

    func submitFaultReport(
        carId: Int,
        faultType: Int,
        description: String,
        images: [String]?,
        locationText: String?,
        orderId: Int? = nil
    ) async throws -> Int {
        var body: [String: Any] = [
            "carId": carId,
            "faultType": faultType,
            "description": description
        ]
        if let images, !images.isEmpty { body["images"] = images }
        if let locationText, !locationText.isEmpty { body["locationText"] = locationText }
        if let orderId { body["orderId"] = orderId }
        let response: ObjectResponse<FaultReportCreateResult> = try await send(
            "/fault/report",
            method: "POST",
            json: body
        )
        guard let id = response.data?.id else {
            throw APIError.server(response.msg ?? "申报失败")
        }
        return id
    }

    // MARK: 里程

    func mileage(carId: Int) async throws -> [BsCarMileage] {
        let response: ListResponse<BsCarMileage> = try await send(
            "/bs-vehicle-owner/vehicle-mileage/list",
            method: "POST",
            json: ["carId": carId]
        )
        return response.data ?? []
    }

    // MARK: 维保

    func maintenanceStations() async throws -> [MaintenanceStation] {
        let response: ListResponse<MaintenanceStation> = try await send(
            "/bs-vehicle-owner/maintenance-service-station/list",
            method: "POST",
            json: [String: Any]()
        )
        return response.data ?? []
    }

    func maintenancePlans(stationId: Int? = nil) async throws -> [MaintenancePlan] {
        var query: [String: String] = [:]
        if let stationId { query["stationId"] = "\(stationId)" }
        let response: ListResponse<MaintenancePlan> = try await send("/bs-vehicle-owner/maintenance-plan/list", query: query)
        return response.data ?? []
    }

    func maintenanceAppointments() async throws -> [MaintenanceAppointment] {
        let response: ListResponse<MaintenanceAppointment> = try await send("/bs-vehicle-owner/maintenance-appointment/list")
        return response.data ?? []
    }

    func startMaintenance(id: Int) async throws {
        let _: ObjectResponse<MaintActionResult> = try await send("/bs-vehicle-owner/maintenance-appointment/\(id)/start", method: "POST")
    }

    func finishMaintenance(id: Int) async throws {
        let _: ObjectResponse<MaintActionResult> = try await send("/bs-vehicle-owner/maintenance-appointment/\(id)/finish", method: "POST")
    }

    func payMaintenance(id: Int) async throws -> MaintActionResult? {
        let response: ObjectResponse<MaintActionResult> = try await send("/bs-vehicle-owner/maintenance-appointment/\(id)/pay", method: "POST")
        return response.data
    }

    func cancelMaintenance(id: Int) async throws {
        let _: ObjectResponse<MaintActionResult> = try await send("/bs-vehicle-owner/maintenance-appointment/\(id)/cancel", method: "POST")
    }

    func createAppointment(
        stationId: Int?,
        stationName: String,
        carId: Int,
        customerName: String,
        customerPhone: String,
        time: String,
        planId: Int? = nil,
        type: Int = 0
    ) async throws -> AppointmentResult? {
        var body: [String: Any] = [
            "maintenanceServiceStationName": stationName,
            "maintenanceTime": time,
            "carId": carId,
            "customerName": customerName,
            "customerPhone": customerPhone,
            "type": type
        ]
        if let stationId { body["maintenanceServiceStationId"] = stationId }
        if let planId { body["planId"] = planId }
        let response: MaintenanceAppointmentResponse = try await send(
            "/bs-vehicle-owner/maintenance-appointment",
            method: "POST",
            json: body
        )
        return response.data
    }

    // MARK: 校区

    func campuses(schoolId: Int = 1) async throws -> [Campus] {
        let response: ListResponse<Campus> = try await send("/common/campus/list", query: ["schoolId": "\(schoolId)"])
        return response.data ?? []
    }

    func switchCampus(campusId: Int) async throws {
        let _: AckResponse = try await send("/user/campus/switch", method: "POST", json: ["campusId": campusId])
    }

    // MARK: 钱包

    func wallet() async throws -> WalletInfo? {
        let response: ObjectResponse<WalletInfo> = try await send("/wallet")
        return response.data
    }

    func walletTransactions() async throws -> [WalletTxn] {
        let response: ListResponse<WalletTxn> = try await send("/wallet/transactions")
        return response.data ?? []
    }

    func recharge(amount: Double, channel: String, idempotencyKey: String) async throws -> RechargeResult {
        do {
            return try await rechargeOnce(amount: amount, channel: channel, idempotencyKey: idempotencyKey)
        } catch APIError.network(_) {
            return try await rechargeOnce(amount: amount, channel: channel, idempotencyKey: idempotencyKey)
        }
    }

    private func rechargeOnce(amount: Double, channel: String, idempotencyKey: String) async throws -> RechargeResult {
        let response: ObjectResponse<RechargeResult> = try await send(
            "/wallet/recharge",
            method: "POST",
            json: ["amount": amount, "channel": channel],
            extraHeaders: ["Idempotency-Key": idempotencyKey]
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "充值失败")
        }
        return result
    }

    // MARK: 卡券 / 月租

    func passProducts() async throws -> [PassProduct] {
        let response: ListResponse<PassProduct> = try await send("/pass/products")
        return response.data ?? []
    }

    func buyPass(productId: Int) async throws -> BuyPassResult {
        let response: ObjectResponse<BuyPassResult> = try await send(
            "/pass/buy",
            method: "POST",
            json: ["productId": productId]
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "购买失败")
        }
        return result
    }

    func myPasses() async throws -> [UserPass] {
        let response: ListResponse<UserPass> = try await send("/pass/mine")
        return response.data ?? []
    }

    func rentMonthly(vehicleId: Int, months: Int = 1) async throws -> RentMonthlyResult {
        let response: ObjectResponse<RentMonthlyResult> = try await send(
            "/rent/monthly",
            method: "POST",
            json: ["vehicleId": vehicleId, "months": months]
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "月租失败")
        }
        return result
    }

    // MARK: 信用

    func creditInfo() async throws -> CreditInfo? {
        let response: ObjectResponse<CreditInfo> = try await send("/credit/me")
        return response.data
    }

    func creditLogs() async throws -> [CreditLog] {
        let response: ListResponse<CreditLog> = try await send("/credit/logs")
        return response.data ?? []
    }

    func creditRules() async throws -> [CreditRule] {
        let response: ListResponse<CreditRule> = try await send("/credit/rules")
        return response.data ?? []
    }

    func learningVideos() async throws -> [LearningVideo] {
        let response: ListResponse<LearningVideo> = try await send("/credit/learning/videos")
        return response.data ?? []
    }

    func completeLearning(videoId: Int) async throws -> LearningResult {
        let response: ObjectResponse<LearningResult> = try await send(
            "/credit/learning/complete",
            method: "POST",
            json: ["videoId": videoId]
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "学习失败")
        }
        return result
    }

    // MARK: 实名 / 驾照

    func realNameMe() async throws -> RealNameInfo? {
        let response: ObjectResponse<RealNameInfo> = try await send("/realname/me")
        return response.data
    }

    func submitRealName(_ body: [String: Any]) async throws {
        let _: AckResponse = try await send("/realname/submit", method: "POST", json: body)
    }

    func licenseMe() async throws -> DriverLicenseInfo? {
        let response: ObjectResponse<DriverLicenseInfo> = try await send("/license/me")
        return response.data
    }

    func submitLicense(_ body: [String: Any]) async throws {
        let _: AckResponse = try await send("/license/submit", method: "POST", json: body)
    }

    // MARK: RFID / 私人车

    func rfidPasses() async throws -> [RfidPass] {
        let response: ListResponse<RfidPass> = try await send("/rfid/passes")
        return response.data ?? []
    }

    func applyRfidPass(passNo: String, remark: String = "") async throws {
        let _: AckResponse = try await send(
            "/rfid/passes/apply",
            method: "POST",
            json: ["passNo": passNo, "remark": remark]
        )
    }

    func rfidPassLost(id: Int) async throws {
        let _: DataIntResponse = try await send("/rfid/passes/\(id)/lost", method: "POST")
    }

    func rfidPassUnlost(id: Int) async throws {
        let _: DataIntResponse = try await send("/rfid/passes/\(id)/unlost", method: "POST")
    }

    func rfidPassCancel(id: Int) async throws {
        let _: DataIntResponse = try await send("/rfid/passes/\(id)/cancel", method: "POST")
    }

    func rfidPassLogs(id: Int) async throws -> [RfidAccessLog] {
        let response: ListResponse<RfidAccessLog> = try await send("/rfid/passes/\(id)/logs")
        return response.data ?? []
    }

    func privateVehicles() async throws -> [PrivateVehicle] {
        let response: ListResponse<PrivateVehicle> = try await send("/private-vehicles")
        return response.data ?? []
    }

    func addPrivateVehicle(
        rfidPassId: Int,
        plateCity: String,
        plateNo: String,
        brand: String,
        model: String,
        color: String,
        vin: String
    ) async throws {
        let _: AckResponse = try await send(
            "/private-vehicles",
            method: "POST",
            json: [
                "rfidPassId": rfidPassId,
                "plateCity": plateCity,
                "plateNo": plateNo,
                "brand": brand,
                "model": model,
                "color": color,
                "vin": vin
            ]
        )
    }

    func deletePrivateVehicle(id: Int) async throws {
        struct EmptyResponse: Decodable { let code: Int?; let msg: String? }
        let _: EmptyResponse = try await send("/private-vehicles/\(id)", method: "DELETE")
    }

    // MARK: 上传

    func uploadImage(data: Data, filename: String) async throws -> String {
        let boundary = "CampusEV-\(UUID().uuidString)"
        guard let url = URL(string: AppConfig.baseURL + "/common/upload") else {
            throw APIError.badURL
        }
        var request = URLRequest(url: url)
        request.httpMethod = "POST"
        request.timeoutInterval = 60
        request.setValue("multipart/form-data; boundary=\(boundary)", forHTTPHeaderField: "Content-Type")
        if let token, !token.isEmpty {
            request.setValue("Bearer \(token)", forHTTPHeaderField: "Authorization")
        }

        var body = Data()
        let disposition = "Content-Disposition: form-data; name=\"file\"; filename=\"\(filename)\"\r\n"
        body.append("--\(boundary)\r\n".data(using: .utf8)!)
        body.append(disposition.data(using: .utf8)!)
        body.append("Content-Type: image/jpeg\r\n\r\n".data(using: .utf8)!)
        body.append(data)
        body.append("\r\n--\(boundary)--\r\n".data(using: .utf8)!)
        request.httpBody = body

        let responseData: Data
        do {
            let (data, _) = try await URLSession.shared.data(for: request)
            responseData = data
        } catch {
            throw APIError.network(error.localizedDescription)
        }

        if let object = try? JSONSerialization.jsonObject(with: responseData) as? [String: Any],
           let code = object["code"] as? Int, code != 200 {
            if code == 401 { throw APIError.unauthorized }
            throw APIError.server((object["msg"] as? String) ?? "上传失败")
        }

        struct UploadPayload: Decodable { let url: String? }
        let decoded = try decoder.decode(ObjectResponse<UploadPayload>.self, from: responseData)
        guard let path = decoded.data?.url, !path.isEmpty else {
            throw APIError.server(decoded.msg ?? "上传失败")
        }
        return path
    }

    // MARK: 调度 / 换电 / 健康

    func dispatchOverview(campusId: Int? = nil) async throws -> DispatchOverview? {
        var query: [String: String] = [:]
        if let campusId { query["campusId"] = "\(campusId)" }
        let response: ObjectResponse<DispatchOverview> = try await send("/ops/dispatch", query: query)
        return response.data
    }

    func swapCabinets(campusId: Int? = nil) async throws -> [SwapCabinet] {
        var query: [String: String] = [:]
        if let campusId { query["campusId"] = "\(campusId)" }
        let response: ListResponse<SwapCabinet> = try await send("/swap/cabinets", query: query)
        return response.data ?? []
    }

    func swapVehicles() async throws -> [SwapVehicle] {
        let response: ListResponse<SwapVehicle> = try await send("/swap/vehicles")
        return response.data ?? []
    }

    func executeSwap(carId: Int, cabinetId: Int) async throws -> SwapResult {
        let response: ObjectResponse<SwapResult> = try await send(
            "/swap/execute",
            method: "POST",
            json: ["carId": carId, "cabinetId": cabinetId]
        )
        guard let result = response.data else {
            throw APIError.server(response.msg ?? "换电失败")
        }
        return result
    }

    func swapRecords() async throws -> [SwapRecord] {
        let response: ListResponse<SwapRecord> = try await send("/swap/records")
        return response.data ?? []
    }

    func vehicleHealth(carId: Int) async throws -> VehicleHealth? {
        let response: ObjectResponse<VehicleHealth> = try await send("/vehicle/health", query: ["carId": "\(carId)"])
        return response.data
    }

    func amapConfig() async throws -> AMapSecrets {
        if let cachedAMap { return cachedAMap }
        guard let token, !token.isEmpty else { throw APIError.unauthorized }
        let response: ObjectResponse<AMapCipherPayload> = try await send("/map/amap")
        guard let payload = response.data else {
            throw APIError.server(response.msg ?? "地图配置获取失败")
        }
        let secrets = try AMapCrypto.open(payload, token: token)
        cachedAMap = secrets
        return secrets
    }

    func rateBrake(rideId: Int, score: Int, comment: String = "") async throws {
        struct BrakeRatingResult: Decodable {
            let carId: Int?
            let brakeScore: Int?
            let healthScore: Int?
        }
        let _: ObjectResponse<BrakeRatingResult> = try await send(
            "/ride/brake-rating",
            method: "POST",
            json: ["rideId": rideId, "score": score, "comment": comment]
        )
    }
}
