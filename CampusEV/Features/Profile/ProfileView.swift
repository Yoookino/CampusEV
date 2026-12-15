import SwiftUI

struct ProfileView: View {
    @EnvironmentObject private var app: AppState

    @State private var showMaintenance = false
    @State private var showLogoutConfirm = false

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 16) {
                    profileHeader
                    statsRow
                    myVehicles
                    menuSection
                    footer
                }
                .padding(.horizontal, 18)
                .padding(.bottom, 30)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("我的")
            .navigationBarTitleDisplayMode(.large)
            .sheet(isPresented: $showMaintenance) {
                MaintenanceView()
                    .environmentObject(app)
            }
            .confirmationDialog("确定退出登录？", isPresented: $showLogoutConfirm, titleVisibility: .visible) {
                Button("退出登录", role: .destructive) { app.logout() }
                Button("取消", role: .cancel) {}
            }
        }
    }

    private var profileHeader: some View {
        ZStack(alignment: .leading) {
            RoundedRectangle(cornerRadius: 24, style: .continuous)
                .fill(Theme.gradDeep)

            Circle()
                .fill(Theme.green.opacity(0.28))
                .frame(width: 140, height: 140)
                .blur(radius: 18)
                .offset(x: 230, y: -40)

            HStack(spacing: 14) {
                ZStack {
                    Circle()
                        .fill(.white.opacity(0.14))
                        .frame(width: 62, height: 62)
                    Text(app.user?.initial ?? "同")
                        .font(.system(size: 24, weight: .bold))
                        .foregroundStyle(.white)
                }

                VStack(alignment: .leading, spacing: 5) {
                    Text(app.user?.displayName ?? "校园用户")
                        .font(.system(size: 20, weight: .bold))
                        .foregroundStyle(.white)
                    if let phone = app.user?.phoneText {
                        Text(phone)
                            .font(.system(size: 12, design: .monospaced))
                            .foregroundStyle(.white.opacity(0.6))
                    }
                    HStack(spacing: 8) {
                        Text(app.roleName)
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(Theme.deep)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(Theme.lime)
                            .clipShape(Capsule())
                        Text("信用 \(app.creditScore)")
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(.white)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(.white.opacity(0.16))
                            .clipShape(Capsule())
                        Text(String(format: "¥%.0f", app.balance))
                            .font(.system(size: 10, weight: .semibold))
                            .foregroundStyle(Theme.deep)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 3)
                            .background(Theme.lime)
                            .clipShape(Capsule())
                    }
                }

                Spacer()
            }
            .padding(20)
        }
        .frame(height: 140)
    }

    private var statsRow: some View {
        HStack(spacing: 10) {
            StatTile(
                icon: "bolt.fill",
                value: String(format: "%.1f", app.totalEnergy),
                label: "累计充电 kWh",
                tint: Theme.green
            )
            StatTile(
                icon: "yensign.circle.fill",
                value: String(format: "%.0f", app.totalSpent),
                label: "累计消费",
                tint: Theme.orange
            )
            StatTile(
                icon: "doc.text.fill",
                value: "\(app.orders.count)",
                label: "订单数",
                tint: Theme.blue
            )
        }
    }

    private var myVehicles: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "我的车辆")

            if app.myCars.isEmpty {
                HStack(spacing: 12) {
                    Image(systemName: "plus.circle.fill")
                        .font(.system(size: 22))
                        .foregroundStyle(Theme.green.opacity(0.7))
                    VStack(alignment: .leading, spacing: 3) {
                        Text("还没有绑定车辆")
                            .font(.system(size: 14, weight: .semibold))
                            .foregroundStyle(Theme.ink)
                        Text("可在「车辆」页浏览校园车队并选择车辆使用")
                            .font(.system(size: 11))
                            .foregroundStyle(Theme.sub)
                    }
                    Spacer()
                }
                .card()
            } else {
                VStack(spacing: 10) {
                    ForEach(app.myCars) { car in
                        NavigationLink {
                            VehicleDetailView(car: car)
                        } label: {
                            HStack(spacing: 12) {
                                CarImageView(path: car.mainImage, height: 52, corner: 12)
                                    .frame(width: 72)
                                VStack(alignment: .leading, spacing: 4) {
                                    Text(car.title)
                                        .font(.system(size: 14, weight: .semibold))
                                        .foregroundStyle(Theme.ink)
                                    PlateView(plate: car.licenseTag ?? "", nature: car.plateNature, compact: true)
                                }
                                Spacer()
                                Image(systemName: "chevron.right")
                                    .font(.system(size: 11, weight: .semibold))
                                    .foregroundStyle(Theme.sub.opacity(0.5))
                            }
                            .card(padding: 10)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
    }

    private var menuSection: some View {
        VStack(spacing: 0) {
            navRow(icon: "wallet.pass.fill", title: "我的钱包", tint: Theme.green) {
                WalletView()
            }
            divider
            navRow(icon: "ticket.fill", title: "我的卡包", tint: Theme.blue) {
                PassView()
            }
            divider
            navRow(icon: "shield.lefthalf.filled", title: "信用分", tint: Theme.orange, detail: "\(app.creditScore)") {
                CreditView()
            }
            divider
            navRow(icon: "person.text.rectangle.fill", title: "实名认证", tint: Theme.deep, detail: VerifyLabels.realName(app.realNameStatus)) {
                RealNameView()
            }
            divider
            navRow(icon: "car.fill", title: "驾驶证", tint: Theme.blue, detail: VerifyLabels.license(app.licenseStatus)) {
                LicenseView()
            }
            divider
            navRow(icon: "wave.3.right", title: "校园通行证", tint: Theme.green, detail: "通行证/私人车") {
                RfidPassView()
            }
            divider
            menuRow(icon: "wrench.and.screwdriver.fill", title: "维保预约", tint: Theme.orange) {
                showMaintenance = true
            }
            divider
            menuRow(icon: "rectangle.portrait.and.arrow.right", title: "退出登录", tint: Theme.red) {
                showLogoutConfirm = true
            }
        }
        .card(padding: 4)
    }

    private var divider: some View {
        Rectangle()
            .fill(Theme.line)
            .frame(height: 1)
            .padding(.leading, 52)
    }

    private func navRow<Destination: View>(
        icon: String,
        title: String,
        tint: Color,
        detail: String? = nil,
        @ViewBuilder destination: () -> Destination
    ) -> some View {
        NavigationLink {
            destination()
                .environmentObject(app)
        } label: {
            menuLabel(icon: icon, title: title, tint: tint, detail: detail)
        }
        .buttonStyle(.plain)
    }

    private func menuRow(
        icon: String,
        title: String,
        tint: Color,
        detail: String? = nil,
        action: @escaping () -> Void
    ) -> some View {
        Button(action: action) {
            menuLabel(icon: icon, title: title, tint: tint, detail: detail)
        }
        .buttonStyle(.plain)
    }

    private func menuLabel(icon: String, title: String, tint: Color, detail: String?) -> some View {
        HStack(spacing: 12) {
            ZStack {
                RoundedRectangle(cornerRadius: 10, style: .continuous)
                    .fill(tint.opacity(0.12))
                    .frame(width: 32, height: 32)
                Image(systemName: icon)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(tint)
            }
            Text(title)
                .font(.system(size: 14, weight: .medium))
                .foregroundStyle(Theme.ink)
            Spacer()
            if let detail {
                Text(detail)
                    .font(.system(size: 12))
                    .foregroundStyle(Theme.sub)
            }
            Image(systemName: "chevron.right")
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.sub.opacity(0.4))
        }
        .padding(.horizontal, 12)
        .padding(.vertical, 12)
    }

    private var footer: some View {
        VStack(spacing: 4) {
            Text("校园电驴 · Campus E-Ride")
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.sub)
            Text("数据库课程设计 · SwiftUI 客户端")
                .font(.system(size: 10))
                .foregroundStyle(Theme.sub.opacity(0.7))
        }
        .padding(.top, 10)
    }
}