import SwiftUI

struct OrdersView: View {
    @EnvironmentObject private var app: AppState

    @State private var filter: OrderFilter = .all
    @State private var selectedOrder: ChargingOrder?

    private enum OrderFilter: String, CaseIterable, Identifiable {
        case all = "全部"
        case active = "进行中"
        case pending = "待支付"
        case done = "已完成"

        var id: String { rawValue }

        var type: Int? {
            switch self {
            case .all: return nil
            case .active: return 1
            case .pending: return 2
            case .done: return 3
            }
        }
    }

    private var filtered: [ChargingOrder] {
        guard let type = filter.type else { return app.orders }
        return app.orders.filter { $0.chargingOrdersType == type }
    }

    var body: some View {
        NavigationStack {
            VStack(spacing: 14) {
                filterBar

                if app.orders.isEmpty {
                    Spacer()
                    EmptyStateView(
                        icon: "doc.text.magnifyingglass",
                        title: "还没有充电订单",
                        subtitle: "去充电页选择一个空闲充电桩开始吧"
                    )
                    Spacer()
                } else if filtered.isEmpty {
                    Spacer()
                    EmptyStateView(icon: "tray", title: "该分类下暂无订单")
                    Spacer()
                } else {
                    ScrollView(showsIndicators: false) {
                        LazyVStack(spacing: 12) {
                            ForEach(filtered) { order in
                                Button {
                                    selectedOrder = order
                                } label: {
                                    orderRow(order)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                        .padding(.horizontal, 18)
                        .padding(.bottom, 28)
                    }
                }
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("我的订单")
            .navigationBarTitleDisplayMode(.large)
            .refreshable { await app.refreshOrders() }
            .sheet(item: $selectedOrder) { order in
                OrderDetailView(order: order)
                    .environmentObject(app)
                    .presentationDetents([.medium, .large])
            }
        }
    }

    private var filterBar: some View {
        ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                ForEach(OrderFilter.allCases) { item in
                    Button {
                        withAnimation(.easeInOut(duration: 0.2)) { filter = item }
                    } label: {
                        Text(item.rawValue)
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(filter == item ? .white : Theme.sub)
                            .padding(.horizontal, 16)
                            .padding(.vertical, 9)
                            .background(filter == item ? Theme.green : Theme.card)
                            .clipShape(Capsule())
                    }
                    .buttonStyle(.plain)
                }
            }
            .padding(.horizontal, 18)
        }
    }

    private func orderRow(_ order: ChargingOrder) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            HStack {
                VStack(alignment: .leading, spacing: 4) {
                    Text(order.chargingStationName ?? "充电站")
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Theme.ink)
                        .lineLimit(1)
                    Text("\(order.chargingPileName ?? "充电桩") · \(DateText.short(order.beginTime ?? order.createTime))")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.sub)
                }
                Spacer()
                StatusChip(text: order.statusText, color: StatusColor.order(order.chargingOrdersType))
            }

            HStack(spacing: 0) {
                metric(order.energyText, "充电量")
                metric(order.durationText, "时长")
                metric(String(format: "¥%.2f", order.amount), "金额")
            }

            HStack {
                PlateView(plate: order.licenseTag ?? "", nature: 1, compact: true)
                Spacer()
                Text("查看详情")
                    .font(.system(size: 12, weight: .semibold))
                    .foregroundStyle(Theme.green)
                Image(systemName: "chevron.right")
                    .font(.system(size: 10, weight: .semibold))
                    .foregroundStyle(Theme.green)
            }
        }
        .card(padding: 16)
    }

    private func metric(_ value: String, _ label: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(value)
                .font(.system(size: 17, weight: .bold, design: .rounded))
                .foregroundStyle(Theme.ink)
            Text(label)
                .font(.system(size: 10))
                .foregroundStyle(Theme.sub)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
    }
}

// MARK: - 订单详情

struct OrderDetailView: View {
    @EnvironmentObject private var app: AppState
    @Environment(\.dismiss) private var dismiss

    let order: ChargingOrder

    @State private var isWorking = false

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    amountHeader
                    detailsCard
                    actions
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 24)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("订单详情")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { dismiss() }
                        .foregroundStyle(Theme.green)
                }
            }
        }
    }

    private var amountHeader: some View {
        VStack(spacing: 10) {
            StatusChip(text: order.statusText, color: StatusColor.order(order.chargingOrdersType))
            Text(String(format: "¥%.2f", order.amount))
                .font(.system(size: 38, weight: .heavy, design: .rounded))
                .foregroundStyle(Theme.ink)
            Text(order.chargingOrdersType == 2 ? "待支付金额" : "订单总额")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 26)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
    }

    private var detailsCard: some View {
        VStack(spacing: 0) {
            row("充电站", order.chargingStationName ?? "—")
            divider
            row("充电桩", order.chargingPileName ?? "—")
            divider
            row("车辆", order.licenseTag ?? order.carModels ?? "—")
            divider
            row("开始时间", DateText.short(order.beginTime))
            divider
            row("结束时间", DateText.short(order.endTime))
            divider
            row("充电量", order.energyText)
            divider
            row("充电时长", order.durationText)
            divider
            row("电费", String(format: "¥%.2f", order.electricityCost ?? 0))
            divider
            row("服务费", String(format: "¥%.2f", order.serviceFee ?? 0))
            divider
            row("订单编号", order.chargingOrdersNo ?? "—", mono: true)
        }
        .card(padding: 4)
    }

    private var divider: some View {
        Rectangle()
            .fill(Theme.line)
            .frame(height: 1)
            .padding(.leading, 14)
    }

    private func row(_ title: String, _ value: String, mono: Bool = false) -> some View {
        HStack {
            Text(title)
                .font(.system(size: 13))
                .foregroundStyle(Theme.sub)
            Spacer()
            Text(value)
                .font(.system(size: 13, weight: .medium, design: mono ? .monospaced : .default))
                .foregroundStyle(Theme.ink)
                .lineLimit(1)
                .minimumScaleFactor(0.7)
        }
        .padding(.horizontal, 14)
        .padding(.vertical, 12)
    }

    @ViewBuilder
    private var actions: some View {
        if order.chargingOrdersType == 1 {
            Button {
                work { try await app.stopCharging(order: order) }
            } label: {
                actionLabel("结束充电", icon: "stop.circle.fill", primary: true)
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !isWorking))
            .disabled(isWorking)
        } else if order.chargingOrdersType == 2 {
            Button {
                work { try await app.pay(order: order) }
            } label: {
                actionLabel(String(format: "余额支付 ¥%.2f", order.amount), icon: "creditcard.fill", primary: true)
            }
            .buttonStyle(PrimaryButtonStyle(enabled: !isWorking))
            .disabled(isWorking)
        } else {
            Text("该订单已完成")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
                .frame(maxWidth: .infinity)
                .padding(.vertical, 14)
        }
    }

    private func actionLabel(_ text: String, icon: String, primary: Bool) -> some View {
        HStack(spacing: 8) {
            if isWorking {
                ProgressView().tint(primary ? .white : Theme.green)
            } else {
                Image(systemName: icon)
                Text(text)
            }
        }
    }

    private func work(_ operation: @escaping () async throws -> Void) {
        isWorking = true
        Task {
            do {
                try await operation()
                dismiss()
            } catch {
                app.showToast(error.localizedDescription)
            }
            isWorking = false
        }
    }
}
