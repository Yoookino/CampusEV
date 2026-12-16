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

/// 提交类接口只判断 code。后端 data 可能是数字，也可能是对象。
struct AckResponse: Decodable {
    let code: Int?
    let msg: String?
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
    let hasMonthlyRent: Bool?
    let monthlyRentVehicleId: Int?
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
    let status: Int?
    let longitude: Double?
    let latitude: Double?
    let healthScore: Int?
    let healthLabel: String?
    let brakeScore: Int?
    let batterySoc: Int?
    let suggestSwap: Bool?
    let offlineReason: String?

    var id: Int { carId }
    var title: String { carName ?? "电动车" }
    var subtitle: String { [carModels, licenseTag].compactMap { $0 }.joined(separator: " · ") }
    var mainImage: String? { imagePaths?.first }
    var rangeText: String {
        if let m = standardTotalMileage { return "\(m) km" }
        return "—"
    }
    var batteryText: String {
        if let soc = batterySoc { return "电量 \(soc)%" }
        if let b = batteryCapacity { return String(format: "%.1f kWh", b) }
        return "—"
    }
    var healthText: String {
        if let score = healthScore { return "健康 \(score)" }
        return healthLabel ?? "健康 —"
    }
    var isOffline: Bool { status == 4 || status == 5 }
    var powerText: String {
        guard let p = totalPower else { return "—" }
        if p >= 50 { return "\(p) W" }
        return "\(p) kW"
    }
    var driveText: String {
        switch driveType {
        case "2": return "双驱"
        case "1": return "后驱"
        case let value? where !value.isEmpty: return value
        default: return "—"
        }
    }
}

struct MineVehicle: Decodable, Identifiable {
    let kind: String?
    let source: String?
    let bindLabel: String?
    let carId: Int?
    let privateVehicleId: Int?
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
    let status: Int?
    let longitude: Double?
    let latitude: Double?
    let healthScore: Int?
    let healthLabel: String?
    let brakeScore: Int?
    let batterySoc: Int?
    let suggestSwap: Bool?
    let offlineReason: String?
    let color: String?
    let vin: String?
    let rfidPassNo: String?
    let scanCode: String?

    var id: String {
        "\(source ?? "campus")-\(kind ?? "private")-\(carId ?? 0)-\(privateVehicleId ?? 0)"
    }

    var title: String { carName ?? "电动车" }
    var isRent: Bool { kind == "rent" }
    var isRFID: Bool { source == "rfid" }
    var mainImage: String? { imagePaths?.first }

    var asCampusCar: BsCar? {
        guard let carId, source != "rfid" else { return nil }
        return BsCar(
            carId: carId,
            carName: carName,
            carModels: carModels,
            licenseTag: licenseTag,
            frameNumber: frameNumber,
            totalPower: totalPower,
            totalTorque: totalTorque,
            batteryCapacity: batteryCapacity,
            batteryBrand: batteryBrand,
            consumeElectricity: consumeElectricity,
            standardTotalMileage: standardTotalMileage,
            driveType: driveType,
            imagePaths: imagePaths,
            theBrandOfTheVehicle: theBrandOfTheVehicle,
            uniqueIdentificationOfTheVehicle: uniqueIdentificationOfTheVehicle,
            conductor: conductor,
            wheelbase: wheelbase,
            curbWeight: curbWeight,
            trunkVolume: trunkVolume,
            createTime: createTime,
            remark: remark,
            plateCity: plateCity,
            plateNature: plateNature,
            plateNatureLabel: plateNatureLabel,
            monthlyRentPrice: monthlyRentPrice,
            conditionLabel: conditionLabel,
            campusId: campusId,
            rentedByMe: rentedByMe,
            rentExpireTime: rentExpireTime,
            status: status,
            longitude: longitude,
            latitude: latitude,
            healthScore: healthScore,
            healthLabel: healthLabel,
            brakeScore: brakeScore,
            batterySoc: batterySoc,
            suggestSwap: suggestSwap,
            offlineReason: offlineReason
        )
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
    let covered: Bool?
    let idleCount: Int?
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
    var powerText: String {
        let kw = chargingPileCapacity ?? 0.24
        if kw > 0 && kw < 3 {
            return String(format: "%.0f W", kw * 1000)
        }
        return chargingPileRateLable ?? "慢充"
    }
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
    let lockExpireTime: String?
    let locked: Bool?
    let cancelTime: String?
    let cancelReason: String?

    var id: Int { chargingOrdersId }
    var statusText: String {
        if let l = chargingOrdersTypeLable, !l.isEmpty { return l }
        switch chargingOrdersType {
        case 1: return "进行中"
        case 2: return "待支付"
        case 3: return "已完成"
        case 4: return "已取消"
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
    let pilePowerKW: Double
    let startDate: Date

    var elapsedMinutes: Double {
        max(0, Date().timeIntervalSince(startDate) / 60)
    }

    private var powerKW: Double {
        pilePowerKW > 0 && pilePowerKW < 3 ? pilePowerKW : 0.48
    }

    var energy: Double { min(1.5, elapsedMinutes / 60 * powerKW) }
    var amount: Double { energy * 1.4 }
    var remainingMinutes: Double { max(0, (1.5 - energy) / powerKW * 60) }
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
    let longitude: Double?
    let latitude: Double?
    let plateCity: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let monthlyRentPrice: Double?
    let conditionLabel: String?
    let rentedByMe: Bool?
    let imagePaths: [String]?
    let healthScore: Int?
    let healthLabel: String?
    let batterySoc: Int?
    let suggestSwap: Bool?

    var id: Int { carId }
    var title: String { carName ?? "电动车" }
    var mainImage: String? { imagePaths?.first }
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
    let lockExpireTime: String?
    let carId: Int?
    let needsBrakeRating: Bool?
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
    let lockExpireTime: String?
    let locked: Bool?
    let cancelTime: String?
    let cancelReason: String?
    let brakeRated: Bool?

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
    let weatherLimit: Int?
    let weatherName: String?
    let weather: String?
    let temperature: String?
    let rainy: Bool?
    let weatherAdvice: String?
    let dispatchStations: [DispatchStation]?
}

struct DispatchStation: Decodable, Identifiable {
    let stationId: Int?
    let name: String?
    let address: String?
    let covered: Bool?
    let idleCount: Int?
    let swapReady: Int?
    let reason: String?
    let recommended: Bool?

    var id: Int { stationId ?? 0 }
}

struct DispatchOverview: Decodable {
    let city: String?
    let weather: String?
    let temperature: String?
    let wind: String?
    let humidity: String?
    let rainy: Bool?
    let severe: Bool?
    let weatherAdvice: String?
    let speedLimit: Int?
    let weatherLimit: Int?
    let stations: [DispatchStation]?
}

struct SwapCabinet: Decodable, Identifiable {
    let id: Int
    let cabinetNo: String?
    let name: String?
    let campusId: Int?
    let stationId: Int?
    let address: String?
    let longitude: Double?
    let latitude: Double?
    let status: Int?
    let readyCount: Int?
    let statusLabel: String?
}

struct SwapVehicle: Decodable, Identifiable {
    let carId: Int
    let carName: String?
    let licenseTag: String?
    let plateNature: Int?
    let plateNatureLabel: String?
    let batterySoc: Int?
    let status: Int?
    let suggestSwap: Bool?
    let amount: Double?
    let paymentMethod: String?

    var id: Int { carId }
    var title: String { carName ?? "电动车" }
}

struct SwapRecord: Decodable, Identifiable {
    let swapId: Int
    let swapNo: String?
    let carId: Int?
    let carName: String?
    let licenseTag: String?
    let cabinetId: Int?
    let cabinetName: String?
    let oldBatteryId: Int?
    let newBatteryId: Int?
    let amount: Double?
    let paymentMethod: String?
    let paymentMethodLabel: String?
    let swapTime: String?

    var id: Int { swapId }
}

struct SwapResult: Decodable {
    let swapId: Int?
    let swapNo: String?
    let batterySoc: Int?
    let amount: Double?
    let paymentMethod: String?
    let balance: Double?
}

struct VehicleHealth: Decodable {
    let carId: Int?
    let healthScore: Int?
    let healthLabel: String?
    let tireScore: Int?
    let batteryScore: Int?
    let brakeScore: Int?
    let batterySoc: Int?
    let batteryHealth: Int?
    let batteryStatus: Int?
    let tireWarning: Int?
    let brakeCount: Int?
    let offline: Bool?
    let offlineReason: String?
    let suggestSwap: Bool?
    let tires: [TirePressure]?
}

struct TirePressure: Decodable, Identifiable {
    let tirePosition: String?
    let pressure: Double?
    let temperature: Double?
    let warningLevel: Int?
    let createTime: String?

    var id: String { tirePosition ?? UUID().uuidString }
    var warningText: String {
        switch warningLevel {
        case 2: return "警告"
        case 1: return "注意"
        default: return "正常"
        }
    }
}

struct MaintenancePlan: Decodable, Identifiable {
    let id: Int
    let stationId: Int?
    let planName: String?
    let maintenanceType: Int?
    let maintenanceTypeLabel: String?
    let price: Double?
    let duration: Int?
}

struct MaintenanceAppointment: Decodable, Identifiable {
    let id: Int
    let appointNo: String?
    let carId: Int?
    let stationId: Int?
    let stationName: String?
    let customerName: String?
    let customerPhone: String?
    let maintenanceTime: String?
    let status: Int?
    let statusLabel: String?
    let totalPrice: Double?
    let createTime: String?

    var statusText: String { statusLabel ?? "—" }
}

struct MaintActionResult: Decodable {
    let id: Int?
    let status: Int?
    let statusLabel: String?
    let balance: Double?
    let amount: Double?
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

    init(from decoder: Decoder) throws {
        let box = try decoder.container(keyedBy: CodingKeys.self)
        id = try box.decodeIfPresent(Int.self, forKey: .id)
        paymentAmount = try box.decodeIfPresent(Double.self, forKey: .paymentAmount)
        if let number = try? box.decodeIfPresent(Int.self, forKey: .paymentId) {
            paymentId = number
        } else if let text = try? box.decodeIfPresent(String.self, forKey: .paymentId) {
            paymentId = Int(text.filter(\.isNumber))
        } else {
            paymentId = nil
        }
    }

    private enum CodingKeys: String, CodingKey {
        case id, paymentAmount, paymentId
    }
}

struct RegisterResult: Decodable {
    let userId: Int?
    let phone: String?
    let token: String?
}

struct FaultReport: Decodable, Identifiable {
    let id: Int
    let reportNo: String?
    let carId: Int?
    let carName: String?
    let licenseTag: String?
    let orderId: Int?
    let source: String?
    let faultType: Int?
    let faultTypeLabel: String?
    let description: String?
    let images: [String]?
    let locationText: String?
    let latitude: Double?
    let longitude: Double?
    let status: Int?
    let statusLabel: String?
    let handler: String?
    let handleRemark: String?
    let createTime: String?
    let updateTime: String?
}

struct FaultReportCreateResult: Decodable {
    let id: Int?
    let reportNo: String?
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
