import SwiftUI

enum AppTab: Int, Hashable {
    case home, charging, vehicles, orders, profile
}

struct RootView: View {
    @EnvironmentObject private var app: AppState

    var body: some View {
        ZStack(alignment: .top) {
            Group {
                if app.isLoggedIn {
                    MainTabView()
                        .transition(.opacity)
                } else {
                    LoginView()
                        .transition(.opacity)
                }
            }

            if let toast = app.toast {
                ToastView(message: toast)
                    .padding(.top, 8)
                    .transition(.move(edge: .top).combined(with: .opacity))
                    .zIndex(10)
            }
        }
        .animation(.easeInOut(duration: 0.25), value: app.isLoggedIn)
        .animation(.spring(duration: 0.35), value: app.toast)
    }
}

struct MainTabView: View {
    @EnvironmentObject private var app: AppState
    @State private var selection: AppTab = {
        #if DEBUG
        if let raw = ProcessInfo.processInfo.environment["CAMPUS_TAB"],
           let value = Int(raw),
           let tab = AppTab(rawValue: value) {
            return tab
        }
        #endif
        return .home
    }()

    var body: some View {
        TabView(selection: $selection) {
            HomeView(selection: $selection)
                .tabItem { Label("首页", systemImage: "house.fill") }
                .tag(AppTab.home)

            ChargingView()
                .tabItem { Label("充电", systemImage: "bolt.fill") }
                .tag(AppTab.charging)

            VehicleListView()
                .tabItem { Label("车辆", systemImage: "bicycle") }
                .tag(AppTab.vehicles)

            OrdersView()
                .tabItem { Label("订单", systemImage: "list.bullet.rectangle.portrait") }
                .tag(AppTab.orders)

            ProfileView()
                .tabItem { Label("我的", systemImage: "person.crop.circle") }
                .tag(AppTab.profile)
        }
        .tint(Theme.green)
        .onReceive(NotificationCenter.default.publisher(for: .switchToCharging)) { _ in
            selection = .charging
        }
    }
}
