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

    func send<T: Decodable>(
        _ path: String,
        method: String = "GET",
        query: [String: String] = [:],
        json: [String: Any]? = nil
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

    // MARK: 车辆

    func cars(pageNum: Int = 1, pageSize: Int = 100, keyword: String? = nil) async throws -> (items: [BsCar], total: Int) {
        var query = ["pageNum": "\(pageNum)", "pageSize": "\(pageSize)"]
        if let keyword, !keyword.isEmpty { query["carName"] = keyword }
        let response: PageResponse<BsCar> = try await send("/bs-car/car/list", query: query)
        return (response.rows ?? [], response.total ?? 0)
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
        return response.data ?? RideLimit(speedLimit: nil, baseLimit: nil, licenseLimit: nil, creditLimit: nil, periodLimit: nil, periodName: nil)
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
            paymentMethod: nil, paymentMethodLabel: nil, balance: nil, paid: nil, status: nil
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

    func createAppointment(
        stationId: Int?,
        stationName: String,
        carId: Int,
        customerName: String,
        customerPhone: String,
        time: String
    ) async throws -> AppointmentResult? {
        var body: [String: Any] = [
            "maintenanceServiceStationName": stationName,
            "maintenanceTime": time,
            "carId": carId,
            "customerName": customerName,
            "customerPhone": customerPhone,
            "type": 0
        ]
        if let stationId { body["maintenanceServiceStationId"] = stationId }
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
        let _: DataIntResponse = try await send("/user/campus/switch", method: "POST", json: ["campusId": campusId])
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

    func recharge(amount: Double, channel: String) async throws -> RechargeResult {
        let response: ObjectResponse<RechargeResult> = try await send(
            "/wallet/recharge",
            method: "POST",
            json: ["amount": amount, "channel": channel]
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
        let _: DataIntResponse = try await send("/realname/submit", method: "POST", json: body)
    }

    func licenseMe() async throws -> DriverLicenseInfo? {
        let response: ObjectResponse<DriverLicenseInfo> = try await send("/license/me")
        return response.data
    }

    func submitLicense(_ body: [String: Any]) async throws {
        let _: DataIntResponse = try await send("/license/submit", method: "POST", json: body)
    }

    // MARK: RFID / 私人车

    func rfidPasses() async throws -> [RfidPass] {
        let response: ListResponse<RfidPass> = try await send("/rfid/passes")
        return response.data ?? []
    }

    func applyRfidPass(passNo: String, remark: String = "") async throws {
        let _: DataIntResponse = try await send(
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
        let _: DataIntResponse = try await send(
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
}
