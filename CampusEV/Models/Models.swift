import Foundation

// MARK: - 通用响应

struct TokenResponse: Decodable {
    let code: Int?
    let msg: String?
    let token: String?
}

struct DataIntResponse: Decodable {
    let code: Int?
    let msg: String?
    let data: Int?
}

struct DataStringResponse: Decodable {
    let code: Int?
    let msg: String?
    let data: String?
}

struct ListResponse<T: Decodable>: Decodable {
    let code: Int?
    let msg: String?
    let data: [T]?
}

struct ObjectResponse<T: Decodable>: Decodable {
    let code: Int?
    let msg: String?
    let data: T?
}

struct PageResponse<T: Decodable>: Decodable {
    let code: Int?
    let msg: String?
    let total: Int?
    let rows: [T]?
}

// MARK: - 用户

struct SysUser: Decodable, Identifiable {
    let userId: Int?
    let userName: String?
    let nickName: String?
    let phonenumber: String?
    let avatar: String?
    let email: String?
    let sex: String?
    let createTime: String?

    var id: Int { userId ?? 0 }
    var displayName: String { (nickName?.isEmpty == false ? nickName : userName) ?? "同学" }
    var initial: String {
        guard let first = displayName.first else { return "用" }
        return first.isNumber ? "用" : String(first)
    }
    var phoneText: String? {
        guard let phone = phonenumber, !phone.isEmpty, phone != displayName else { return nil }
        return phone
    }
}

struct UserInfoResponse: Decodable {
    let code: Int?
    let msg: String?
    let user: SysUser?
    let roles: [String]?
    let cars: [UserCar]?
    let permissions: [String]?
    let schoolId: Int?
    let campusId: Int?
    let campusName: String?
    let realNameStatus: Int?
    let licenseStatus: Int?
    let creditScore: Int?
    let balance: Double?
}

// MARK: - 车辆

struct BsCar: Decodable, Identifiable {
    let carId: Int
    let carName: String?
    let carModels: String?
    let licenseTag: String?
    let frameNumber: String?
    let totalPower: Int?
    let totalTorque: Int?
    let batteryCapacity: Double?
    let batteryBrand: String?
    let consumeElectricity: Double?
    let standardTotalMileage: Int?
    let driveType: String?
    let imagePaths: [String]?
    let theBrandOfTheVehicle: String?
    let uniqueIdentificationOfTheVehicle: String?
    let conductor: Int?
    let wheelbase: Int?
    let curbWeight: Int?
    let trunkVolume: Int?
    let createTime: String?
    let remark: String?
    let plateCity: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let monthlyRentPrice: Double?
    let conditionLabel: String?
    let campusId: Int?
    let rentedByMe: Bool?
    let rentExpireTime: String?

    var id: Int { carId }
    var title: String { carName ?? "电动车" }
    var subtitle: String { [carModels, licenseTag].compactMap { $0 }.joined(separator: " · ") }
    var mainImage: String? { imagePaths?.first }
    var rangeText: String {
        if let m = standardTotalMileage { return "\(m) km" }
        return "—"
    }
    var batteryText: String {
        if let b = batteryCapacity { return String(format: "%.1f kWh", b) }
        return "—"
    }
}

struct UserCar: Decodable, Identifiable {
    let userCarId: Int?
    let carId: Int?
    let isDefault: Int?
    let car: BsCar?

    var id: Int { userCarId ?? carId ?? 0 }
}

// MARK: - 充电站 / 充电桩

struct ChargingStation: Decodable, Identifiable {
    let chargingStationId: Int
    let chargingStationName: String?
    let chargingStationAddr: String?
    let longitude: Double?
    let latitude: Double?
    let electricityPrice: Double?
    let picPath: String?
    let distance: Double?
    let bsChargingPileList: [ChargingPile]?

    var id: Int { chargingStationId }
    var name: String { chargingStationName ?? "充电站" }
    var coordinate: (Double, Double)? {
        guard let lat = latitude, let lon = longitude else { return nil }
        return (lat, lon)
    }
    var piles: [ChargingPile] { bsChargingPileList ?? [] }
    var freeCount: Int { piles.filter { $0.chargingPileState == 3 }.count }
}

struct ChargingPile: Decodable, Identifiable {
    let chargingPileId: Int
    let chargingStationId: Int?
    let chargingPileName: String?
    let chargingPileNo: String?
    let chargingPileState: Int?
    let chargingPileStateLable: String?
    let chargingPileRateLable: String?
    let chargingVoltageLable: String?
    let chargingPileCapacity: Double?
    let chargingPileAddr: String?
    let chargingPileType: String?
    let chargingPileFranchisees: String?
    let chargingStationName: String?
    let chargingDuration: String?
    let licenseTag: String?

    var id: Int { chargingPileId }
    var name: String { chargingPileName ?? "充电桩" }
    var stateText: String {
        if let l = chargingPileStateLable, !l.isEmpty { return l }
        switch chargingPileState {
        case 1: return "报警"
        case 2: return "运行中"
        case 3: return "空闲"
        case 5: return "连接中"
        default: return "未知"
        }
    }
    var isFree: Bool { chargingPileState == 3 }
}

// MARK: - 充电订单

struct ChargingOrder: Decodable, Identifiable {
    let chargingOrdersId: Int
    let chargingOrdersNo: String?
    let chargingOrdersType: Int?
    let chargingOrdersTypeLable: String?
    let chargingStationId: Int?
    let chargingStationName: String?
    let chargingPileId: Int?
    let chargingPileName: String?
    let chargingPileNo: String?
    let carId: Int?
    let licenseTag: String?
    let carModels: String?
    let chargedQuantity: Double?
    let chargingDuration: Double?
    let estimatedRemainingDuration: Double?
    let totalOrderAmount: Double?
    let electricityCost: Double?
    let serviceFee: Double?
    let paymentAmount: Double?
    let pendingPaymentAmount: Double?
    let paidAmount: Double?
    let actualPaymentAmount: Double?
    let beginTime: String?
    let endTime: String?
    let paymentMethod: String?
    let paymentTime: String?
    let createTime: String?
    let updateTime: String?

    var id: Int { chargingOrdersId }
    var statusText: String {
        if let l = chargingOrdersTypeLable, !l.isEmpty { return l }
        switch chargingOrdersType {
        case 1: return "进行中"
        case 2: return "待支付"
        case 3: return "已完成"
        default: return "未知"
        }
    }
    var amount: Double { totalOrderAmount ?? paymentAmount ?? pendingPaymentAmount ?? 0 }
    var energyText: String { String(format: "%.2f kWh", chargedQuantity ?? 0) }
    var durationText: String {
        guard let d = chargingDuration else { return "—" }
        return DurationText.short(minutes: d)
    }
}

struct RealtimeCharging: Decodable {
    let homeChargingOrdersId: Int?
    let carId: Int?
    let homeChargingPileId: Int?
    let beginTime: String?
    let endTime: String?
    let chargedQuantity: Double?
    let chargingDuration: Double?
    let estimatedRemainingDuration: Double?
    let powerCut: Bool?
    let balance: Double?
}

/// 本地演示会话：后端消息队列不可用时，用于演示「开始充电 → 实时数据 → 结束」流程。
/// 不会写入服务器，UI 上始终标注为演示。
struct DemoSession: Identifiable {
    let id = UUID()
    let stationName: String
    let pileName: String
    let carTitle: String
    let carId: Int
    let startDate: Date

    var elapsedMinutes: Double {
        max(0, Date().timeIntervalSince(startDate) / 60)
    }

    var energy: Double { elapsedMinutes * 0.6 }
    var amount: Double { energy * 1.3 }
    var remainingMinutes: Double { max(0, 60 - elapsedMinutes) }
    var durationText: String { DurationText.short(minutes: elapsedMinutes) }
}

// MARK: - 骑行（共享电单车）

struct NearbyVehicle: Decodable, Identifiable {
    let carId: Int
    let carName: String?
    let carModels: String?
    let licenseTag: String?
    let status: Int?
    let currentStationId: Int?
    let plateCity: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let monthlyRentPrice: Double?
    let conditionLabel: String?
    let rentedByMe: Bool?

    var id: Int { carId }
    var title: String { carName ?? "电动车" }
}

struct RideStartResult: Decodable {
    let rideId: Int
    let rideNo: String?
    let speedLimit: Int?
    let feeMode: String?
    let feeModeLabel: String?
    let balance: Double?
}

struct ActiveRide: Decodable {
    let rideId: Int
    let rideNo: String?
    let carId: Int?
    let carName: String?
    let licenseTag: String?
    let startStationName: String?
    let startTime: String?
    let durationMin: Double?
    let distanceKm: Double?
    let amount: Double?
    let plateCity: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let speedLimit: Int?
    let feeMode: String?
    let feeModeLabel: String?
    let powerCut: Bool?
    let balance: Double?
}

struct RideEndResult: Decodable {
    let rideId: Int?
    let amount: Double?
    let durationMin: Double?
    let distanceKm: Double?
    let paymentMethod: String?
    let paymentMethodLabel: String?
    let balance: Double?
    let paid: Bool?
    let status: Int?
}

struct RideOrder: Decodable, Identifiable {
    let rideId: Int
    let rideNo: String?
    let carId: Int?
    let carName: String?
    let licenseTag: String?
    let plateCity: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let paymentMethod: String?
    let paymentMethodLabel: String?
    let feeMode: String?
    let feeModeLabel: String?
    let startStationId: Int?
    let startStationName: String?
    let endStationId: Int?
    let endStationName: String?
    let startTime: String?
    let endTime: String?
    let durationMin: Double?
    let distanceKm: Double?
    let amount: Double?
    let status: Int?
    let statusLabel: String?
    let createTime: String?

    var id: Int { rideId }
    var statusText: String { statusLabel ?? "—" }
    var durationText: String { DurationText.short(minutes: durationMin ?? 0) }
    var distanceText: String { String(format: "%.2f km", distanceKm ?? 0) }
    var amountText: String { String(format: "¥%.2f", amount ?? 0) }
    var amountValue: Double { amount ?? 0 }
}

// MARK: - 校区 / 钱包 / 卡券

struct Campus: Decodable, Identifiable {
    let id: Int
    let schoolId: Int?
    let name: String
    let address: String?
    let longitude: Double?
    let latitude: Double?
}

struct WalletInfo: Decodable {
    let balance: Double?
    let totalRecharge: Double?
    let totalSpend: Double?
}

struct WalletTxn: Decodable, Identifiable {
    let id: Int
    let txnNo: String?
    let txnType: Int?
    let txnTypeLabel: String?
    let amount: Double?
    let balanceBefore: Double?
    let balanceAfter: Double?
    let channel: String?
    let channelLabel: String?
    let remark: String?
    let createTime: String?

    var signedAmountText: String {
        let value = amount ?? 0
        return String(format: value >= 0 ? "+¥%.2f" : "-¥%.2f", abs(value))
    }
}

struct RechargeResult: Decodable {
    let balance: Double?
    let txnNo: String?
}

struct PassProduct: Decodable, Identifiable {
    let id: Int
    let name: String
    let count: Int?
    let validDays: Int?
    let price: Double?
    let description: String?
}

struct UserPass: Decodable, Identifiable {
    let passId: Int
    let name: String?
    let kind: Int?
    let kindLabel: String?
    let vehicleId: Int?
    let totalCount: Int?
    let remainingCount: Int?
    let startTime: String?
    let expireTime: String?
    let status: Int?
    let statusLabel: String?

    var id: Int { passId }
}

struct BuyPassResult: Decodable {
    let passId: Int?
    let name: String?
    let remainingCount: Int?
    let expireTime: String?
    let balance: Double?
}

struct RentMonthlyResult: Decodable {
    let price: Double?
    let expireTime: String?
    let balance: Double?
}

struct CreditInfo: Decodable {
    let score: Int?
    let status: String?
    let statusLabel: String?
    let academicYear: String?
    let todayLearnPoints: Int?
    let monthLearnPoints: Int?
    let dailyLimit: Int?
    let monthlyLimit: Int?
    let nextResetDate: String?
}

struct CreditLog: Decodable, Identifiable {
    let id: Int
    let changeAmount: Int?
    let beforeScore: Int?
    let afterScore: Int?
    let type: Int?
    let typeLabel: String?
    let reason: String?
    let createTime: String?
}

struct CreditRule: Decodable, Identifiable {
    let id: Int
    let code: String?
    let name: String?
    let category: Int?
    let categoryLabel: String?
    let points: Int?
    let description: String?
}

struct LearningVideo: Decodable, Identifiable {
    let id: Int
    let title: String?
    let description: String?
    let durationSec: Int?
    let points: Int?
    let cover: String?
    let learnedToday: Bool?
}

struct LearningResult: Decodable {
    let points: Int?
    let score: Int?
    let todayLearnPoints: Int?
    let monthLearnPoints: Int?
}

struct RealNameInfo: Decodable {
    let id: Int?
    let idType: Int?
    let realName: String?
    let idNumber: String?
    let idFrontImg: String?
    let idBackImg: String?
    let studentNo: String?
    let schoolId: Int?
    let campusId: Int?
    let studentCardImg: String?
    let status: Int?
    let statusLabel: String?
    let rejectReason: String?
    let createTime: String?
    let reviewedAt: String?
}

struct DriverLicenseInfo: Decodable {
    let id: Int?
    let licenseNo: String?
    let licenseClass: String?
    let validFrom: String?
    let validUntil: String?
    let imagePath: String?
    let status: Int?
    let statusLabel: String?
    let rejectReason: String?
    let createTime: String?
    let reviewedAt: String?
}

struct RfidPass: Decodable, Identifiable {
    let id: Int
    let passNo: String?
    let status: Int?
    let statusLabel: String?
    let remark: String?
    let issuedAt: String?
    let createTime: String?
    let boundVehicleId: Int?
    let boundPlate: String?
}

struct RfidAccessLog: Decodable, Identifiable {
    let id: Int
    let gateName: String?
    let direction: Int?
    let directionLabel: String?
    let accessTime: String?
}

struct PrivateVehicle: Decodable, Identifiable {
    let id: Int
    let plateCity: String?
    let plateNo: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let brand: String?
    let model: String?
    let color: String?
    let vin: String?
    let rfidPassId: Int?
    let rfidPassNo: String?
    let status: Int?
    let createTime: String?
}

struct RideLimit: Decodable {
    let speedLimit: Int?
    let baseLimit: Int?
    let licenseLimit: Int?
    let creditLimit: Int?
    let periodLimit: Int?
    let periodName: String?
}

// MARK: - 里程 / 维保

struct BsCarMileage: Decodable, Identifiable {
    let bsCarMileageId: Int
    let carId: Int?
    let carMileage: Double?
    let createTime: String?

    var id: Int { bsCarMileageId }
}

struct MaintenanceStation: Decodable, Identifiable {
    let id: Int?
    let serviceStationName: String?
    let cityId: String?
    let remark: String?

    var ident: Int { id ?? 0 }
}

struct MaintenanceAppointmentResponse: Decodable {
    let code: Int?
    let msg: String?
    let data: AppointmentResult?
}

struct AppointmentResult: Decodable {
    let id: Int?
    let paymentAmount: Double?
    let paymentId: Int?
}

// MARK: - 展示辅助

enum DurationText {
    static func short(minutes: Double) -> String {
        if minutes >= 60 {
            return String(format: "%.1f h", minutes / 60)
        }
        return String(format: "%.0f min", minutes)
    }

    static func clock(minutes: Double) -> String {
        let total = Int(minutes * 60)
        let h = total / 3600
        let m = (total % 3600) / 60
        let s = total % 60
        return String(format: "%02d:%02d:%02d", h, m, s)
    }
}

enum DateText {
    static func short(_ raw: String?) -> String {
        guard let raw, !raw.isEmpty else { return "—" }
        if raw.count >= 16 {
            let idx = raw.index(raw.startIndex, offsetBy: 16)
            return String(raw[..<idx])
        }
        return raw
    }

    static func month(_ raw: String?) -> String {
        guard let raw, raw.count >= 7 else { return "—" }
        let idx = raw.index(raw.startIndex, offsetBy: 7)
        return String(raw[..<idx])
    }

    static func nowString() -> String {
        let f = DateFormatter()
        f.dateFormat = "yyyy-MM-dd HH:mm:ss"
        return f.string(from: Date())
    }
}
