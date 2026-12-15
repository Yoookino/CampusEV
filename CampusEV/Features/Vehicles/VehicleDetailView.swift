import SwiftUI
import Charts

struct VehicleDetailView: View {
    @EnvironmentObject private var app: AppState
    let car: BsCar

    @State private var mileage: [BsCarMileage] = []
    @State private var isLoadingMileage = false
    @State private var showMaintenance = false
    @State private var rentBusy = false
    @State private var showRentConfirm = false

    private var liveCar: BsCar {
        app.fleet.first(where: { $0.carId == car.carId }) ?? car
    }

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 18) {
                hero
                rentSection
                specGrid
                mileageSection
                actionSection
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 30)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle(car.title)
        .navigationBarTitleDisplayMode(.inline)
        .task { await loadMileage() }
        .sheet(isPresented: $showMaintenance) {
            MaintenanceView(presetCar: car)
                .environmentObject(app)
        }
        .confirmationDialog("确认月租", isPresented: $showRentConfirm, titleVisibility: .visible) {
            Button("月租 1 个月（从余额扣款）") { Task { await rentMonthly() } }
            Button("取消", role: .cancel) {}
        } message: {
            Text(String(format: "价格 ¥%.0f/月", liveCar.monthlyRentPrice ?? 0))
        }
    }

    private var rentSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "月租")
            VStack(alignment: .leading, spacing: 8) {
                Text(String(format: "月租价格 ¥%.0f/月", liveCar.monthlyRentPrice ?? 0))
                    .font(.system(size: 15, weight: .semibold))
                if let cond = liveCar.conditionLabel {
                    Text("车况 \(cond)")
                        .font(.system(size: 12))
                        .foregroundStyle(Theme.sub)
                }
                if liveCar.rentedByMe == true {
                    Text("已月租 · 到期 \(DateText.short(liveCar.rentExpireTime))")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.green)
                } else {
                    Button {
                        showRentConfirm = true
                    } label: {
                        HStack {
                            if rentBusy { ProgressView().tint(.white) }
                            Text("月租 1 个月")
                        }
                    }
                    .buttonStyle(PrimaryButtonStyle(enabled: !rentBusy))
                    .disabled(rentBusy)
                }
            }
            .card(padding: 14)
        }
    }

    private func rentMonthly() async {
        rentBusy = true
        defer { rentBusy = false }
        do {
            _ = try await APIClient.shared.rentMonthly(vehicleId: car.carId)
            await app.refreshProfile()
            await app.loadFleet()
            app.showToast("月租成功")
        } catch {
            app.showToast(error.localizedDescription)
        }
    }

    private var hero: some View {
        VStack(alignment: .leading, spacing: 14) {
            CarImageView(path: car.mainImage, height: 210, corner: 24)

            VStack(alignment: .leading, spacing: 8) {
                HStack(alignment: .firstTextBaseline) {
                    Text(car.title)
                        .font(.system(size: 26, weight: .heavy))
                        .foregroundStyle(Theme.ink)
                    Text(car.carModels ?? "")
                        .font(.system(size: 13, weight: .medium))
                        .foregroundStyle(Theme.sub)
                    Spacer()
                    StatusChip(text: "可租用", color: Theme.green)
                }

                PlateView(plate: liveCar.licenseTag ?? "", nature: liveCar.plateNature)

                HStack(spacing: 8) {
                    heroTag(icon: "bolt.fill", text: car.rangeText)
                    heroTag(icon: "battery.75", text: car.batteryText)
                    heroTag(icon: "gauge.with.dots.needle.33percent", text: "\(car.totalPower ?? 0) kW")
                }
                .padding(.top, 4)
            }
        }
    }

    private func heroTag(icon: String, text: String) -> some View {
        HStack(spacing: 5) {
            Image(systemName: icon)
                .font(.system(size: 10, weight: .semibold))
            Text(text)
                .font(.system(size: 12, weight: .semibold))
        }
        .foregroundStyle(Theme.deep)
        .padding(.horizontal, 10)
        .padding(.vertical, 6)
        .background(Theme.mint)
        .clipShape(Capsule())
    }

    private var specGrid: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "车辆参数")
            LazyVGrid(columns: [GridItem(.flexible()), GridItem(.flexible())], spacing: 10) {
                specItem("品牌", car.theBrandOfTheVehicle ?? "—")
                specItem("驱动形式", car.driveType == "2" ? "四驱" : "两驱")
                specItem("总扭矩", "\(car.totalTorque ?? 0) N·m")
                specItem("百公里电耗", "\(car.consumeElectricity ?? 0) kWh")
                specItem("车长", "\(car.conductor ?? 0) mm")
                specItem("轴距", "\(car.wheelbase ?? 0) mm")
                specItem("整备质量", "\(car.curbWeight ?? 0) kg")
                specItem("车架号", car.frameNumber ?? "—")
            }
        }
    }

    private func specItem(_ title: String, _ value: String) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            Text(title)
                .font(.system(size: 11))
                .foregroundStyle(Theme.sub)
            Text(value)
                .font(.system(size: 13, weight: .semibold))
                .foregroundStyle(Theme.ink)
                .lineLimit(1)
                .minimumScaleFactor(0.75)
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .padding(12)
        .background(Theme.card)
        .clipShape(RoundedRectangle(cornerRadius: 14, style: .continuous))
    }

    private var mileageSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "行驶里程")

            if isLoadingMileage {
                LoadingRow(text: "读取里程记录")
                    .card()
            } else if mileage.isEmpty {
                EmptyStateView(icon: "chart.line.downtrend.xyaxis", title: "暂无里程记录")
                    .card()
            } else {
                VStack(alignment: .leading, spacing: 10) {
                    Chart(mileage) { item in
                        AreaMark(
                            x: .value("月份", DateText.month(item.createTime)),
                            y: .value("里程", item.carMileage ?? 0)
                        )
                        .foregroundStyle(
                            LinearGradient(
                                colors: [Theme.green.opacity(0.35), Theme.green.opacity(0.02)],
                                startPoint: .top,
                                endPoint: .bottom
                            )
                        )

                        LineMark(
                            x: .value("月份", DateText.month(item.createTime)),
                            y: .value("里程", item.carMileage ?? 0)
                        )
                        .foregroundStyle(Theme.green)
                        .lineStyle(StrokeStyle(lineWidth: 2.5, lineCap: .round))
                    }
                    .frame(height: 170)
                    .chartXAxis {
                        AxisMarks { _ in
                            AxisValueLabel()
                        }
                    }
                }
                .card()
            }
        }
    }

    private var actionSection: some View {
        HStack(spacing: 12) {
            Button {
                showMaintenance = true
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "wrench.and.screwdriver.fill")
                    Text("预约维保")
                }
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(Theme.deep)
                .frame(maxWidth: .infinity)
                .frame(height: 50)
                .background(Theme.mint)
                .clipShape(RoundedRectangle(cornerRadius: 15, style: .continuous))
            }

            Button {
                tabToCharging()
            } label: {
                HStack(spacing: 6) {
                    Image(systemName: "bolt.fill")
                    Text("去充电")
                }
                .font(.system(size: 15, weight: .semibold))
                .foregroundStyle(.white)
                .frame(maxWidth: .infinity)
                .frame(height: 50)
                .background(Theme.gradGreen)
                .clipShape(RoundedRectangle(cornerRadius: 15, style: .continuous))
            }
        }
    }

    private func tabToCharging() {
        showMaintenance = false
        NotificationCenter.default.post(name: .switchToCharging, object: nil)
    }

    private func loadMileage() async {
        guard mileage.isEmpty else { return }
        isLoadingMileage = true
        defer { isLoadingMileage = false }
        do {
            let items = try await APIClient.shared.mileage(carId: car.carId)
            let sorted = items.sorted { ($0.createTime ?? "") < ($1.createTime ?? "") }
            mileage = Array(sorted.suffix(12))
        } catch {
            mileage = []
        }
    }
}

extension Notification.Name {
    static let switchToCharging = Notification.Name("switchToCharging")
}
