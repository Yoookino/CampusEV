import PhotosUI
import SwiftUI
import UIKit

struct ProfileView: View {
    @EnvironmentObject private var app: AppState

    @State private var showMaintenance = false
    @State private var showFault = false
    @State private var showSwap = false
    @State private var showLogoutConfirm = false
    @State private var avatarItem: PhotosPickerItem?
    @State private var uploadingAvatar = false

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
            .sheet(isPresented: $showFault) {
                FaultReportView()
                    .environmentObject(app)
            }
            .sheet(isPresented: $showSwap) {
                SwapView()
                    .environmentObject(app)
            }
            .confirmationDialog("确定退出登录？", isPresented: $showLogoutConfirm, titleVisibility: .visible) {
                Button("退出登录", role: .destructive) { app.logout() }
                Button("取消", role: .cancel) {}
            }
            .onChange(of: avatarItem) { _, item in
                guard let item else { return }
                Task { await uploadAvatar(item) }
            }
        }
    }

    private func uploadAvatar(_ item: PhotosPickerItem) async {
        uploadingAvatar = true
        defer {
            uploadingAvatar = false
            avatarItem = nil
        }
        do {
            guard let data = try await item.loadTransferable(type: Data.self) else {
                app.showToast("无法读取照片")
                return
            }
            let jpeg = UIImage(data: data)?.jpegData(compressionQuality: 0.82) ?? data
            await app.uploadAvatar(jpeg)
        } catch {
            app.showToast("头像上传失败")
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
                PhotosPicker(selection: $avatarItem, matching: .images) {
                    ZStack(alignment: .bottomTrailing) {
                        ZStack {
                            Circle()
                                .fill(.white.opacity(0.14))
                                .frame(width: 62, height: 62)
                            if let url = AppConfig.assetURL(app.user?.avatar) {
                                AsyncImage(url: url) { phase in
                                    if case .success(let image) = phase {
                                        image
                                            .resizable()
                                            .scaledToFill()
                                    } else {
                                        Text(app.user?.initial ?? "同")
                                            .font(.system(size: 24, weight: .bold))
                                            .foregroundStyle(.white)
                                    }
                                }
                                .frame(width: 62, height: 62)
                                .clipShape(Circle())
                            } else {
                                Text(app.user?.initial ?? "同")
                                    .font(.system(size: 24, weight: .bold))
                                    .foregroundStyle(.white)
                            }
                            if uploadingAvatar {
                                Circle()
                                    .fill(.black.opacity(0.35))
                                    .frame(width: 62, height: 62)
                                ProgressView()
                                    .tint(.white)
                            }
                        }
                        Image(systemName: "camera.fill")
                            .font(.system(size: 9, weight: .bold))
                            .foregroundStyle(Theme.deep)
                            .frame(width: 20, height: 20)
                            .background(Theme.lime)
                            .clipShape(Circle())
                            .offset(x: 2, y: 2)
                    }
                }
                .buttonStyle(.plain)
                .disabled(uploadingAvatar)
                .accessibilityLabel("更换头像")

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
            HStack {
                SectionTitle(title: "我的车辆")
                Spacer()
                NavigationLink {
                    MyVehiclesView()
                } label: {
                    Text("全部")
                        .font(.system(size: 12, weight: .semibold))
                        .foregroundStyle(Theme.green)
                }
            }

            if app.myVehicles.isEmpty {
                NavigationLink {
                    MyVehiclesView()
                } label: {
                    HStack(spacing: 12) {
                        Image(systemName: "plus.circle.fill")
                            .font(.system(size: 22))
                            .foregroundStyle(Theme.green.opacity(0.7))
                        VStack(alignment: .leading, spacing: 3) {
                            Text("还没有我的车辆")
                                .font(.system(size: 14, weight: .semibold))
                                .foregroundStyle(Theme.ink)
                            Text("私人车可通过通行证添加，校园车可在详情页办理月租")
                                .font(.system(size: 11))
                                .foregroundStyle(Theme.sub)
                        }
                        Spacer()
                        Image(systemName: "chevron.right")
                            .font(.system(size: 11, weight: .semibold))
                            .foregroundStyle(Theme.sub.opacity(0.5))
                    }
                    .card()
                }
                .buttonStyle(.plain)
            } else {
                VStack(spacing: 10) {
                    ForEach(app.myVehicles.prefix(3)) { item in
                        if let car = item.asCampusCar {
                            NavigationLink {
                                VehicleDetailView(car: car)
                            } label: {
                                mineRow(item)
                            }
                            .buttonStyle(.plain)
                        } else {
                            mineRow(item)
                        }
                    }
                }
            }
        }
    }

    private func mineRow(_ item: MineVehicle) -> some View {
        HStack(spacing: 12) {
            CarImageView(path: item.mainImage, height: 52, corner: 12)
                .frame(width: 72)
            VStack(alignment: .leading, spacing: 4) {
                Text(item.title)
                    .font(.system(size: 14, weight: .semibold))
                    .foregroundStyle(Theme.ink)
                PlateView(plate: item.licenseTag ?? "", nature: item.plateNature, compact: true)
                Text(item.bindLabel ?? (item.isRent ? "月租车辆" : "私人车辆"))
                    .font(.system(size: 10))
                    .foregroundStyle(Theme.sub)
            }
            Spacer()
            Image(systemName: "chevron.right")
                .font(.system(size: 11, weight: .semibold))
                .foregroundStyle(Theme.sub.opacity(0.5))
        }
        .card(padding: 10)
    }

    private var menuSection: some View {
        VStack(spacing: 0) {
            navRow(icon: "wallet.pass.fill", title: "我的钱包", tint: Theme.green) {
                WalletView()
            }
            divider
            navRow(icon: "bicycle", title: "我的车辆", tint: Theme.green, detail: app.myVehicles.isEmpty ? nil : "\(app.myVehicles.count)") {
                MyVehiclesView()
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
            menuRow(icon: "battery.100.bolt", title: "校园换电", tint: Theme.blue) {
                showSwap = true
            }
            divider
            if app.hasMonthlyRent {
                menuRow(icon: "wrench.and.screwdriver.fill", title: "维保预约", tint: Theme.orange) {
                    showMaintenance = true
                }
            } else {
                menuRow(icon: "exclamationmark.triangle.fill", title: "故障申报", tint: Theme.orange) {
                    showFault = true
                }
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