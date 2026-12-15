import SwiftUI

struct PassView: View {
    @EnvironmentObject private var app: AppState

    @State private var passes: [UserPass] = []
    @State private var products: [PassProduct] = []
    @State private var buyingId: Int?
    @State private var confirmProduct: PassProduct?

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 18) {
                myPassesSection
                productsSection
                Text("月卡购买后不绑定车辆，全校区通用；月租在车辆详情页按月租用指定车辆。")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
                    .frame(maxWidth: .infinity, alignment: .leading)
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("我的卡包")
        .navigationBarTitleDisplayMode(.inline)
        .task { await reload() }
        .refreshable { await reload() }
        .confirmationDialog("确认购买", isPresented: Binding(
            get: { confirmProduct != nil },
            set: { if !$0 { confirmProduct = nil } }
        ), titleVisibility: .visible) {
            if let p = confirmProduct {
                Button("购买 \(p.name) ¥\(String(format: "%.0f", p.price ?? 0))") {
                    Task { await buy(p) }
                }
            }
            Button("取消", role: .cancel) { confirmProduct = nil }
        }
    }

    private var myPassesSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "我的卡券")
            if passes.isEmpty {
                EmptyStateView(icon: "ticket", title: "暂无卡券")
                    .card()
            } else {
                VStack(spacing: 8) {
                    ForEach(passes) { pass in
                        passRow(pass)
                    }
                }
            }
        }
    }

    private func passRow(_ pass: UserPass) -> some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack {
                Text(pass.kindLabel ?? "卡券")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.blue)
                Spacer()
                StatusChip(text: pass.statusLabel ?? "—", color: StatusColor.pass(pass.status))
            }
            Text(pass.name ?? "—")
                .font(.system(size: 15, weight: .bold))
                .foregroundStyle(Theme.ink)
            if pass.kind == 1, let total = pass.totalCount, let remain = pass.remainingCount {
                Text("剩余 \(remain)/\(total) 次")
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
            }
            if let exp = pass.expireTime {
                Text("有效期至 \(DateText.short(exp))")
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
            }
        }
        .card(padding: 14)
    }

    private var productsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "购买次卡")
            if products.isEmpty {
                LoadingRow(text: "加载产品")
            } else {
                VStack(spacing: 10) {
                    ForEach(products) { product in
                        productCard(product)
                    }
                }
            }
        }
    }

    private func productCard(_ product: PassProduct) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            Text(product.name)
                .font(.system(size: 16, weight: .bold))
                .foregroundStyle(Theme.ink)
            Text("\(product.count ?? 0) 次 · \(product.validDays ?? 0) 天有效")
                .font(.system(size: 12))
                .foregroundStyle(Theme.sub)
            if let desc = product.description, !desc.isEmpty {
                Text(desc)
                    .font(.system(size: 11))
                    .foregroundStyle(Theme.sub)
            }
            HStack {
                Text(String(format: "¥%.0f", product.price ?? 0))
                    .font(.system(size: 20, weight: .heavy, design: .rounded))
                    .foregroundStyle(Theme.green)
                Spacer()
                Button {
                    confirmProduct = product
                } label: {
                    Text(buyingId == product.id ? "购买中…" : "购买")
                        .font(.system(size: 13, weight: .semibold))
                        .foregroundStyle(.white)
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                        .background(Theme.green)
                        .clipShape(Capsule())
                }
                .disabled(buyingId != nil)
            }
        }
        .card(padding: 14)
    }

    private func reload() async {
        do {
            async let p = APIClient.shared.myPasses()
            async let pr = APIClient.shared.passProducts()
            passes = try await p
            products = try await pr
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private func buy(_ product: PassProduct) async {
        buyingId = product.id
        defer { buyingId = nil; confirmProduct = nil }
        do {
            _ = try await APIClient.shared.buyPass(productId: product.id)
            await app.refreshProfile()
            await reload()
            app.showToast("购买成功")
        } catch {
            let msg = error.localizedDescription
            app.showToast(msg)
        }
    }
}