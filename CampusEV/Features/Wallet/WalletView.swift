import SwiftUI

struct WalletView: View {
    @EnvironmentObject private var app: AppState

    @State private var wallet: WalletInfo?
    @State private var transactions: [WalletTxn] = []
    @State private var showAmountPicker = false
    @State private var showCustomAmount = false
    @State private var customAmount = ""
    @State private var pendingAmount: Double?
    @State private var showPayment = false
    @State private var isLoading = true

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                balanceCard
                SectionTitle(title: "交易记录")
                if transactions.isEmpty && !isLoading {
                    EmptyStateView(icon: "yensign.circle", title: "暂无流水")
                        .card()
                } else {
                    VStack(spacing: 8) {
                        ForEach(transactions) { txn in
                            txnRow(txn)
                        }
                    }
                }
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("我的钱包")
        .navigationBarTitleDisplayMode(.inline)
        .task { await load() }
        .refreshable { await load() }
        .confirmationDialog("充值金额", isPresented: $showAmountPicker, titleVisibility: .visible) {
            Button("¥10") { beginRecharge(10) }
            Button("¥20") { beginRecharge(20) }
            Button("¥50") { beginRecharge(50) }
            Button("¥100") { beginRecharge(100) }
            Button("自定义金额") { showCustomAmount = true }
            Button("取消", role: .cancel) {}
        }
        .alert("自定义充值", isPresented: $showCustomAmount) {
            TextField("金额（元）", text: $customAmount)
                .keyboardType(.decimalPad)
            Button("确认") {
                if let v = Double(customAmount.trimmingCharacters(in: .whitespaces)), v > 0 {
                    beginRecharge(v)
                }
                customAmount = ""
            }
            Button("取消", role: .cancel) { customAmount = "" }
        }
        .sheet(isPresented: $showPayment, onDismiss: { pendingAmount = nil }) {
            if let amount = pendingAmount {
                SimPaymentSheet(amount: amount) { channel in
                    Task { await recharge(amount: amount, channel: channel) }
                }
            }
        }
    }

    private var balanceCard: some View {
        VStack(alignment: .leading, spacing: 16) {
            Text("账户余额")
                .font(.system(size: 13, weight: .medium))
                .foregroundStyle(.white.opacity(0.75))
            Text(String(format: "¥%.2f", wallet?.balance ?? app.balance))
                .font(.system(size: 36, weight: .heavy, design: .rounded))
                .foregroundStyle(.white)
            HStack(spacing: 16) {
                miniStat("累计充值", wallet?.totalRecharge ?? 0)
                miniStat("累计消费", wallet?.totalSpend ?? 0)
            }
            Button {
                showAmountPicker = true
            } label: {
                Text("充值")
                    .font(.system(size: 15, weight: .semibold))
                    .foregroundStyle(Theme.deep)
                    .frame(maxWidth: .infinity)
                    .frame(height: 44)
                    .background(.white)
                    .clipShape(RoundedRectangle(cornerRadius: 12, style: .continuous))
            }
        }
        .padding(20)
        .background(Theme.gradDeep)
        .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
    }

    private func miniStat(_ title: String, _ value: Double) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(.system(size: 10))
                .foregroundStyle(.white.opacity(0.6))
            Text(String(format: "¥%.0f", value))
                .font(.system(size: 14, weight: .bold, design: .rounded))
                .foregroundStyle(.white)
        }
    }

    private func txnRow(_ txn: WalletTxn) -> some View {
        HStack(alignment: .top, spacing: 12) {
            VStack(alignment: .leading, spacing: 4) {
                Text("\(txn.txnTypeLabel ?? "交易")\(txn.remark.map { " · \($0)" } ?? "")")
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                    .lineLimit(2)
                Text(DateText.short(txn.createTime))
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
                if let channel = txn.channelLabel {
                    Text(channel)
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.sub)
                }
            }
            Spacer()
            VStack(alignment: .trailing, spacing: 4) {
                Text(txn.signedAmountText)
                    .font(.system(size: 16, weight: .bold, design: .rounded))
                    .foregroundStyle((txn.amount ?? 0) >= 0 ? Theme.green : Theme.red)
                if let after = txn.balanceAfter {
                    Text(String(format: "余额 ¥%.2f", after))
                        .font(.system(size: 10))
                        .foregroundStyle(Theme.sub)
                }
            }
        }
        .card(padding: 14)
    }

    private func beginRecharge(_ amount: Double) {
        pendingAmount = amount
        showPayment = true
    }

    private func load() async {
        isLoading = true
        defer { isLoading = false }
        do {
            wallet = try await APIClient.shared.wallet()
            transactions = try await APIClient.shared.walletTransactions()
            if let bal = wallet?.balance { app.balance = bal }
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private func recharge(amount: Double, channel: String) async {
        let idempotencyKey = UUID().uuidString
        do {
            let result = try await APIClient.shared.recharge(amount: amount, channel: channel, idempotencyKey: idempotencyKey)
            if let bal = result.balance { app.balance = bal }
            await app.refreshProfile()
            await load()
            app.showToast("充值成功")
        } catch {
            app.showToast(error.localizedDescription)
        }
    }
}