import SwiftUI

struct MyVehiclesView: View {
    @EnvironmentObject private var app: AppState
    @State private var isLoading = false

    private var privateVehicles: [MineVehicle] {
        app.myVehicles.filter { $0.kind != "rent" }
    }

    private var rentedVehicles: [MineVehicle] {
        app.myVehicles.filter { $0.isRent }
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                if isLoading && app.myVehicles.isEmpty {
                    LoadingRow(text: "正在加载我的车辆")
                } else if app.myVehicles.isEmpty {
                    EmptyStateView(
                        icon: "bicycle",
                        title: "还没有我的车辆",
                        subtitle: "私人车辆可通过校园通行证添加；校园车辆可在详情页办理月租"
                    )
                    .card()
                } else {
                    if !rentedVehicles.isEmpty {
                        section(title: "月租车辆", items: rentedVehicles)
                    }
                    if !privateVehicles.isEmpty {
                        section(title: "私人车辆", items: privateVehicles)
                    }
                }
            }
            .padding(.horizontal, 18)
            .padding(.top, 8)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("我的车辆")
        .navigationBarTitleDisplayMode(.large)
        .task { await reload() }
        .refreshable { await reload() }
    }

    private func section(title: String, items: [MineVehicle]) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: title)
            VStack(spacing: 10) {
                ForEach(items) { item in
                    if let car = item.asCampusCar {
                        NavigationLink {
                            VehicleDetailView(car: car)
                        } label: {
                            row(item)
                        }
                        .buttonStyle(.plain)
                    } else {
                        row(item)
                    }
                }
            }
        }
    }

    private func row(_ item: MineVehicle) -> some View {
        HStack(spacing: 12) {
            CarImageView(path: item.mainImage, height: 56, corner: 12)
                .frame(width: 78)
            VStack(alignment: .leading, spacing: 4) {
                HStack(spacing: 6) {
                    Text(item.title)
                        .font(.system(size: 15, weight: .semibold))
                        .foregroundStyle(Theme.ink)
                    StatusChip(text: item.bindLabel ?? (item.isRent ? "月租车辆" : "私人车辆"), color: item.isRent ? Theme.orange : Theme.blue)
                }
                PlateView(plate: item.licenseTag ?? "", nature: item.plateNature, compact: true)
                if item.isRent, let expire = item.rentExpireTime, !expire.isEmpty {
                    Text("租约至 \(DateText.short(expire))")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.sub)
                } else if item.isRFID, let pass = item.rfidPassNo, !pass.isEmpty {
                    Text("通行证 \(pass)")
                        .font(.system(size: 11))
                        .foregroundStyle(Theme.sub)
                }
            }
            Spacer()
            if item.asCampusCar != nil {
                Image(systemName: "chevron.right")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(Theme.sub.opacity(0.5))
            }
        }
        .card(padding: 10)
    }

    private func reload() async {
        isLoading = true
        defer { isLoading = false }
        await app.loadMyVehicles()
    }
}
