import Foundation
import SwiftUI

enum Theme {
    static let green = Color(hex: 0x12B76A)
    static let deep = Color(hex: 0x0B3B2E)
    static let mint = Color(hex: 0xE7F8EF)
    static let lime = Color(hex: 0x9BE15D)
    static let bg = Color(hex: 0xF4F7F5)
    static let card = Color.white
    static let orange = Color(hex: 0xFF8A3D)
    static let red = Color(hex: 0xE5484D)
    static let blue = Color(hex: 0x3B82F6)
    static let ink = Color(hex: 0x10231C)
    static let sub = Color(hex: 0x7A8C84)
    static let line = Color(hex: 0xE6ECE8)

    static let gradGreen = LinearGradient(
        colors: [Color(hex: 0x16C172), Color(hex: 0x0B8F55)],
        startPoint: .topLeading,
        endPoint: .bottomTrailing
    )
    static let gradDeep = LinearGradient(
        colors: [Color(hex: 0x0E4B39), Color(hex: 0x07271D)],
        startPoint: .topLeading,
        endPoint: .bottomTrailing
    )
}

extension Color {
    init(hex: UInt) {
        self.init(
            .sRGB,
            red: Double((hex >> 16) & 0xFF) / 255,
            green: Double((hex >> 8) & 0xFF) / 255,
            blue: Double(hex & 0xFF) / 255,
            opacity: 1
        )
    }
}

enum AppConfig {
    /// 云端后端：Go + MySQL（Azure VPS，Nginx + Cloudflare，`/dev-api`）
    /// DEBUG 可用环境变量 `CAMPUS_BASE_URL` 指向本机 `http://127.0.0.1:8088/dev-api`
    static var baseURL: String {
        #if DEBUG
        if let override = ProcessInfo.processInfo.environment["CAMPUS_BASE_URL"], !override.isEmpty {
            return override
        }
        #endif
        return "https://bike-api.yokino.top/dev-api"
    }
    static var assetHost: String { baseURL }

    static func assetURL(_ path: String?) -> URL? {
        guard let path, !path.isEmpty else { return nil }
        if path.hasPrefix("http://") || path.hasPrefix("https://") {
            return URL(string: path)
        }
        var relative = path
        if relative.hasPrefix("/dev-api/") {
            relative = String(relative.dropFirst("/dev-api".count))
        } else if relative == "/dev-api" {
            relative = "/"
        }
        if !relative.hasPrefix("/") {
            relative = "/" + relative
        }
        var allowed = CharacterSet.urlPathAllowed
        allowed.insert(charactersIn: "/")
        let encoded = relative.addingPercentEncoding(withAllowedCharacters: allowed) ?? relative
        return URL(string: assetHost + encoded)
    }
    /// 校园中心坐标（大连 · 周水子），用于计算附近站点距离
    static let campusLat = 38.953351
    static let campusLon = 121.525461
}
