import SwiftUI

struct PlateView: View {
    let plate: String
    var nature: Int? = 1
    var compact: Bool = false

    private var isPrivate: Bool { (nature ?? 1) == 2 }

    private var displayText: String {
        let trimmed = plate.trimmingCharacters(in: .whitespacesAndNewlines)
        guard !trimmed.isEmpty else { return "未上牌" }
        if trimmed.contains("(") || trimmed.contains("（") {
            return trimmed
        }
        let label = isPrivate ? "私人" : "营运"
        return "\(trimmed)(\(label))"
    }

    private var topColor: Color { isPrivate ? Color(hex: 0x4F9BFF) : Color(hex: 0xFFD54A) }
    private var midColor: Color { isPrivate ? Color(hex: 0xA7CCFF) : Color(hex: 0xFFE79A) }
    private var inkColor: Color { isPrivate ? Color(hex: 0x0B3B8C) : Color(hex: 0x5A4300) }

    var body: some View {
        Text(displayText)
            .font(.system(size: compact ? 11 : 15, weight: .bold))
            .foregroundStyle(inkColor)
            .lineLimit(1)
            .minimumScaleFactor(0.75)
            .padding(.horizontal, compact ? 8 : 12)
            .frame(height: compact ? 24 : 34)
            .background(
                LinearGradient(
                    colors: [topColor, midColor, .white],
                    startPoint: .top,
                    endPoint: .bottom
                )
            )
            .clipShape(RoundedRectangle(cornerRadius: compact ? 6 : 8, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: compact ? 6 : 8, style: .continuous)
                    .stroke(inkColor.opacity(0.35), lineWidth: 1)
            )
    }
}

enum VerifyLabels {
    static func realName(_ status: Int) -> String {
        switch status {
        case 2: return "已认证"
        case 1: return "审核中"
        case 3: return "已驳回"
        default: return "未认证"
        }
    }

    static func license(_ status: Int) -> String {
        switch status {
        case 2: return "已认证"
        case 1: return "审核中"
        case 3: return "已驳回"
        case 4: return "已过期"
        default: return "未认证"
        }
    }
}