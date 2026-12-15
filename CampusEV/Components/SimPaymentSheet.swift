import SwiftUI

struct SimPaymentSheet: View {
    let amount: Double
    let onConfirm: (String) -> Void

    @Environment(\.dismiss) private var dismiss
    @State private var channel = "WECHAT"
    @State private var paying = false

    var body: some View {
        VStack(spacing: 0) {
            Capsule()
                .fill(Theme.line)
                .frame(width: 40, height: 4)
                .padding(.top, 10)

            Text("模拟支付")
                .font(.system(size: 17, weight: .bold))
                .foregroundStyle(Theme.ink)
                .padding(.top, 16)

            Text(String(format: "¥%.2f", amount))
                .font(.system(size: 40, weight: .heavy, design: .rounded))
                .foregroundStyle(Theme.ink)
                .padding(.top, 8)

            Text("选择支付方式")
                .font(.system(size: 13))
                .foregroundStyle(Theme.sub)
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, 22)
                .padding(.top, 24)

            VStack(spacing: 10) {
                payOption(id: "WECHAT", title: "微信支付", icon: "message.fill", tint: Color(hex: 0x09BB07))
                payOption(id: "ALIPAY", title: "支付宝", icon: "a.circle.fill", tint: Color(hex: 0x1677FF))
                payOption(id: "CAMPUS_CARD", title: "校园卡", icon: "creditcard.fill", tint: Theme.deep)
            }
            .padding(.horizontal, 18)
            .padding(.top, 10)

            Spacer(minLength: 20)

            Button {
                guard !paying else { return }
                paying = true
                Task {
                    try? await Task.sleep(nanoseconds: 500_000_000)
                    onConfirm(channel)
                    paying = false
                    dismiss()
                }
            } label: {
                HStack {
                    if paying {
                        ProgressView().tint(.white)
                    } else {
                        Text("确认支付")
                    }
                }
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !paying))
            .disabled(paying)
            .padding(.horizontal, 18)
            .padding(.bottom, 24)
        }
        .background(Theme.bg.ignoresSafeArea())
        .presentationDetents([.medium])
        .presentationDragIndicator(.hidden)
    }

    private func payOption(id: String, title: String, icon: String, tint: Color) -> some View {
        let selected = channel == id
        return Button {
            channel = id
        } label: {
            HStack(spacing: 12) {
                Image(systemName: icon)
                    .font(.system(size: 18, weight: .semibold))
                    .foregroundStyle(.white)
                    .frame(width: 36, height: 36)
                    .background(tint)
                    .clipShape(RoundedRectangle(cornerRadius: 10, style: .continuous))
                Text(title)
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                Spacer()
                Image(systemName: selected ? "checkmark.circle.fill" : "circle")
                    .foregroundStyle(selected ? Theme.green : Theme.sub.opacity(0.4))
            }
            .padding(14)
            .background(selected ? Theme.mint : Theme.card)
            .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
            .overlay(
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .stroke(selected ? Theme.green.opacity(0.4) : Theme.line, lineWidth: 1)
            )
        }
        .buttonStyle(.plain)
    }
}