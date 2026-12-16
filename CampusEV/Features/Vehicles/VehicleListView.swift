import SwiftUI

struct VehicleListView: View {
    @EnvironmentObject private var app: AppState
    @State private var keyword = ""

    var body: some View {
        NavigationStack {
            ScrollView(showsIndicators: false) {
                VStack(spacing: 14) {
                    searchBar

                    HStack {
                        Text(keyword.isEmpty ? "共 \(app.fleetTotal) 辆" : "匹配 \(displayCars.count) 辆")
                            .font(.system(size: 12, weight: .medium))
                            .foregroundStyle(Theme.sub)
                        Spacer()
                    }
                    .padding(.horizontal, 4)

                    if app.isLoadingFleet && app.fleet.isEmpty {
                        LoadingRow(text: "正在加载车辆")
                    } else if displayCars.isEmpty {
                        EmptyStateView(
                            icon: "bicycle",
                            title: "没有找到车辆",
                            subtitle: "试试换个关键词，或下拉刷新"
                        )
                        .card()
                    } else {
                        LazyVStack(spacing: 12) {
                            ForEach(displayCars) { car in
                                NavigationLink {
                                    VehicleDetailView(car: car)
                                } label: {
                                    row(car)
                                }
                                .buttonStyle(.plain)
                            }
                        }
                    }
                }
                .padding(.horizontal, 18)
                .padding(.top, 8)
                .padding(.bottom, 28)
            }
            .background(Theme.bg.ignoresSafeArea())
            .navigationTitle("校园车辆")
            .navigationBarTitleDisplayMode(.large)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    NavigationLink {
                        MyVehiclesView()
                    } label: {
                        Text("我的车辆")
                            .font(.system(size: 13, weight: .semibold))
                            .foregroundStyle(Theme.green)
                    }
                }
            }
            .refreshable {
                await app.loadFleet(keyword: keyword)
                await app.loadMyVehicles()
            }
        }
    }

    private var displayCars: [BsCar] {
        let trimmed = keyword.trimmingCharacters(in: .whitespaces)
        guard !trimmed.isEmpty else { return app.fleet }
        return app.fleet.filter {
            ($0.title + " " + ($0.licenseTag ?? "") + " " + ($0.carModels ?? ""))
                .localizedCaseInsensitiveContains(trimmed)
        }
    }

    private var searchBar: some View {
        HStack(spacing: 10) {
            Image(systemName: "magnifyingglass")
                .foregroundStyle(Theme.sub)
            TextField("搜索车型，如：小牛", text: $keyword)
                .font(.system(size: 14))
                .submitLabel(.search)
                .onSubmit {
                    Task { if app.fleet.isEmpty { await app.loadFleet() } }
                }
            if !keyword.isEmpty {
                Button {
                    keyword = ""
                } label: {
                    Image(systemName: "xmark.circle.fill")
                        .foregroundStyle(Theme.sub.opacity(0.6))
                }
            }
        }
        .padding(.horizontal, 14)
        .frame(height: 46)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 15, style: .continuous))
    }

    private func row(_ car: BsCar) -> some View {
        HStack(spacing: 14) {
            CarImageView(path: car.mainImage, height: 86, corner: 14)
                .frame(width: 122)

            VStack(alignment: .leading, spacing: 6) {
                Text(car.title)
                    .font(.system(size: 16, weight: .bold))
                    .foregroundStyle(Theme.ink)
                PlateView(plate: car.licenseTag ?? "", nature: car.plateNature, compact: true)

                HStack(spacing: 8) {
                    tag("续航 \(car.rangeText)", color: Theme.green)
                    tag(car.healthText, color: car.isOffline ? Theme.red : Theme.blue)
                    if car.isOffline {
                        tag(car.offlineReason ?? "维修中", color: Theme.orange)
                    }
                }
            }

            Spacer(minLength: 0)

            Image(systemName: "chevron.right")
                .font(.system(size: 12, weight: .semibold))
                .foregroundStyle(Theme.sub.opacity(0.5))
        }
        .card(padding: 12)
    }

    private func tag(_ text: String, color: Color) -> some View {
        Text(text)
            .font(.system(size: 10, weight: .medium))
            .foregroundStyle(color)
            .padding(.horizontal, 7)
            .padding(.vertical, 3)
            .background(color.opacity(0.1))
            .clipShape(Capsule())
    }
}
