import SwiftUI

// MARK: - 卡片

struct CardBackground: ViewModifier {
    var padding: CGFloat = 16
    var radius: CGFloat = 20

    func body(content: Content) -> some View {
        content
            .padding(padding)
            .background(Theme.card)
            .clipShape(RoundedRectangle(cornerRadius: radius, style: .continuous))
            .shadow(color: Color.black.opacity(0.045), radius: 14, x: 0, y: 6)
    }
}

extension View {
    func card(padding: CGFloat = 16, radius: CGFloat = 20) -> some View {
        modifier(CardBackground(padding: padding, radius: radius))
    }
}

// MARK: - 标题

struct SectionTitle: View {
    let title: String
    var actionTitle: String? = nil
    var action: (() -> Void)? = nil

    var body: some View {
        HStack {
            Text(title)
                .font(.system(size: 17, weight: .bold))
                .foregroundStyle(Theme.ink)
            Spacer()
            if let actionTitle, let action {
                Button(actionTitle, action: action)
                    .font(.system(size: 13, weight: .medium))
                    .foregroundStyle(Theme.green)
            }
        }
    }
}

// MARK: - 状态胶囊

struct StatusChip: View {
    let text: String
    let color: Color

    var body: some View {
        Text(text)
            .font(.system(size: 11, weight: .semibold))
            .padding(.horizontal, 9)
            .padding(.vertical, 4)
            .foregroundStyle(color)
            .background(color.opacity(0.12))
            .clipShape(Capsule())
    }
}

// MARK: - 数据块

struct StatTile: View {
    let icon: String
    let value: String
    let label: String
    var tint: Color = Theme.green

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            Image(systemName: icon)
                .font(.system(size: 16, weight: .semibold))
                .foregroundStyle(tint)
                .frame(width: 32, height: 32)
                .background(tint.opacity(0.12))
                .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
            Text(value)
                .font(.system(size: 19, weight: .bold, design: .rounded))
                .foregroundStyle(Theme.ink)
                .lineLimit(1)
                .minimumScaleFactor(0.7)
            Text(label)
                .font(.system(size: 11, weight: .medium))
                .foregroundStyle(Theme.sub)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(14)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
    }
}

// MARK: - 按钮

struct PrimaryButtonStyle: ButtonStyle {
    var enabled: Bool = true

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.system(size: 16, weight: .semibold))
            .foregroundStyle(.white)
            .frame(maxWidth: .infinity)
            .frame(height: 52)
            .background(enabled ? AnyShapeStyle(Theme.gradGreen) : AnyShapeStyle(Color.gray.opacity(0.35)))
            .clipShape(RoundedRectangle(cornerRadius: 16, style: .continuous))
            .scaleEffect(configuration.isPressed ? 0.98 : 1)
            .animation(.easeOut(duration: 0.15), value: configuration.isPressed)
    }
}

// MARK: - 车辆图片

struct CarImageView: View {
    let path: String?
    var height: CGFloat = 150
    var corner: CGFloat = 16

    var body: some View {
        ZStack {
            LinearGradient(
                colors: [Theme.mint, Color(hex: 0xDDF3E7)],
                startPoint: .topLeading,
                endPoint: .bottomTrailing
            )
            if let url = imageURL {
                AsyncImage(url: url) { phase in
                    switch phase {
                    case .success(let image):
                        image
                            .resizable()
                            .scaledToFill()
                    default:
                        placeholder
                    }
                }
            } else {
                placeholder
            }
        }
        .frame(height: height)
        .clipShape(RoundedRectangle(cornerRadius: corner, style: .continuous))
    }

    private var imageURL: URL? {
        guard let path, !path.isEmpty else { return nil }
        if path.hasPrefix("http") { return URL(string: path) }
        let encoded = path.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? path
        return URL(string: AppConfig.assetHost + encoded)
    }

    private var placeholder: some View {
        Image(systemName: "bolt.car.fill")
            .font(.system(size: 44, weight: .regular))
            .foregroundStyle(Theme.green.opacity(0.45))
    }
}

// MARK: - 空状态

struct EmptyStateView: View {
    let icon: String
    let title: String
    var subtitle: String? = nil

    var body: some View {
        VStack(spacing: 12) {
            Image(systemName: icon)
                .font(.system(size: 34, weight: .light))
                .foregroundStyle(Theme.sub.opacity(0.6))
            Text(title)
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.ink.opacity(0.8))
            if let subtitle {
                Text(subtitle)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
                    .multilineTextAlignment(.center)
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 36)
    }
}

// MARK: - 加载

struct LoadingRow: View {
    var text: String = "加载中…"

    var body: some View {
        HStack(spacing: 10) {
            ProgressView()
                .tint(Theme.green)
            Text(text)
                .font(.system(size: 13))
                .foregroundStyle(Theme.sub)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 24)
    }
}

// MARK: - 状态配色

enum StatusColor {
    static func order(_ type: Int?) -> Color {
        switch type {
        case 1: return Theme.blue
        case 2: return Theme.orange
        case 3: return Theme.green
        default: return Theme.sub
        }
    }

    static func pile(_ state: Int?) -> Color {
        switch state {
        case 1: return Theme.red
        case 2: return Theme.blue
        case 3: return Theme.green
        case 5: return Theme.orange
        default: return Theme.sub
        }
    }

    static func ride(_ status: Int?) -> Color {
        switch status {
        case 1: return Theme.green
        case 2: return Theme.orange
        case 3: return Theme.blue
        default: return Theme.sub
        }
    }

    static func pass(_ status: Int?) -> Color {
        switch status {
        case 1: return Theme.green
        case 2: return Theme.sub
        default: return Theme.orange
        }
    }
}

// MARK: - Toast

struct ToastView: View {
    let message: String

    var body: some View {
        Text(message)
            .font(.system(size: 13, weight: .medium))
            .foregroundStyle(.white)
            .padding(.horizontal, 16)
            .padding(.vertical, 11)
            .background(Theme.deep.opacity(0.94))
            .clipShape(Capsule())
            .shadow(color: .black.opacity(0.18), radius: 12, y: 6)
            .padding(.horizontal, 32)
    }
}
