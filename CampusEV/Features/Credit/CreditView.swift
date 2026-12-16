import SwiftUI

struct CreditView: View {
    @EnvironmentObject private var app: AppState

    @State private var info: CreditInfo?
    @State private var logs: [CreditLog] = []
    @State private var rules: [CreditRule] = []
    @State private var videos: [LearningVideo] = []
    @State private var learningVideo: LearningVideo?
    @State private var learnProgress: Double = 0

    var body: some View {
        ScrollView(showsIndicators: false) {
            VStack(spacing: 16) {
                scoreCard
                learnSection
                rulesSection
                logsSection
            }
            .padding(.horizontal, 18)
            .padding(.bottom, 28)
        }
        .background(Theme.bg.ignoresSafeArea())
        .navigationTitle("信用分")
        .navigationBarTitleDisplayMode(.inline)
        .task { await reload() }
        .refreshable { await reload() }
        .sheet(isPresented: Binding(
            get: { learningVideo != nil },
            set: { if !$0 { learningVideo = nil } }
        )) {
            if let video = learningVideo {
                learningSheet(video)
            }
        }
    }

    private var score: Int { info?.score ?? app.creditScore }

    private var scoreCard: some View {
        VStack(alignment: .leading, spacing: 14) {
            HStack(alignment: .firstTextBaseline) {
                Text("\(score)")
                    .font(.system(size: 48, weight: .heavy, design: .rounded))
                    .foregroundStyle(.white)
                Text("/ 100")
                    .font(.system(size: 16, weight: .semibold))
                    .foregroundStyle(.white.opacity(0.7))
                Spacer()
                StatusChip(text: info?.statusLabel ?? "正常", color: statusColor)
            }

            ProgressView(value: Double(score), total: 100)
                .tint(.white)

            if info?.status == "banned" {
                Text("信用分低于 40，骑行功能已禁用（充电、维保仍可使用）；完成学习可恢复")
                    .font(.system(size: 12))
                    .foregroundStyle(.white.opacity(0.9))
            } else if info?.status == "limited" {
                Text("信用分低于 60，骑行限速 15 km/h")
                    .font(.system(size: 12))
                    .foregroundStyle(.white.opacity(0.9))
            }

            Text("每个学年 9 月 1 日重置 · 下次重置 \(info?.nextResetDate ?? "—")")
                .font(.system(size: 11))
                .foregroundStyle(.white.opacity(0.65))

            HStack {
                Text("今日学习 \(info?.todayLearnPoints ?? 0)/\(info?.dailyLimit ?? 5)")
                Spacer()
                Text("本月 \(info?.monthLearnPoints ?? 0)/\(info?.monthlyLimit ?? 20)")
            }
            .font(.system(size: 11, weight: .medium))
            .foregroundStyle(.white.opacity(0.8))
        }
        .padding(20)
        .background(Theme.gradGreen)
        .clipShape(RoundedRectangle(cornerRadius: 22, style: .continuous))
    }

    private var statusColor: Color {
        switch info?.status {
        case "banned": return Theme.red
        case "limited": return Theme.orange
        default: return Theme.lime
        }
    }

    private var learnSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "学习视频")
            if videos.isEmpty {
                EmptyStateView(icon: "play.rectangle", title: "暂无视频")
                    .card()
            } else {
                VStack(spacing: 8) {
                    ForEach(videos) { video in
                        Button {
                            learningVideo = video
                        } label: {
                            HStack(spacing: 12) {
                                CarImageView(path: video.cover, height: 64, corner: 12)
                                    .frame(width: 86)

                                VStack(alignment: .leading, spacing: 4) {
                                    Text(video.title ?? "视频")
                                        .font(.system(size: 14, weight: .semibold))
                                        .foregroundStyle(Theme.ink)
                                        .lineLimit(2)
                                        .fixedSize(horizontal: false, vertical: true)
                                    Text(durationText(video.durationSec))
                                        .font(.system(size: 11))
                                        .foregroundStyle(Theme.sub)
                                }
                                .frame(maxWidth: .infinity, alignment: .leading)
                                Spacer(minLength: 8)
                                if video.learnedToday == true {
                                    Text("今日已学")
                                        .font(.system(size: 10, weight: .semibold))
                                        .foregroundStyle(Theme.sub)
                                } else {
                                    Text("+\(video.points ?? 0) 分")
                                        .font(.system(size: 12, weight: .bold))
                                        .foregroundStyle(Theme.green)
                                }
                            }
                            .card(padding: 12)
                        }
                        .buttonStyle(.plain)
                    }
                }
            }
        }
    }

    private func learningSheet(_ video: LearningVideo) -> some View {
        NavigationStack {
            VStack(spacing: 20) {
                CarImageView(path: video.cover, height: 160, corner: 18)
                Text(video.title ?? "学习")
                    .font(.system(size: 18, weight: .bold))
                ProgressView(value: learnProgress)
                    .padding(.horizontal)
                Text("模拟播放中…")
                    .font(.system(size: 13))
                    .foregroundStyle(Theme.sub)
            }
            .padding()
            .task {
                learnProgress = 0
                withAnimation(.linear(duration: 2)) { learnProgress = 1 }
                try? await Task.sleep(nanoseconds: 2_100_000_000)
                do {
                    let result = try await APIClient.shared.completeLearning(videoId: video.id)
                    app.showToast("+\(result.points ?? 0) 分")
                    if let s = result.score { app.creditScore = s }
                    await reload()
                    learningVideo = nil
                } catch {
                    app.showToast(error.localizedDescription)
                    learningVideo = nil
                }
            }
            .navigationTitle("安全学习")
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .topBarTrailing) {
                    Button("关闭") { learningVideo = nil }
                }
            }
        }
        .presentationDetents([.medium])
    }

    private var rulesSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "扣分规则")
            VStack(spacing: 0) {
                ForEach(rules) { rule in
                    HStack {
                        VStack(alignment: .leading, spacing: 3) {
                            Text(rule.categoryLabel ?? "")
                                .font(.system(size: 10))
                                .foregroundStyle(Theme.sub)
                            Text(rule.name ?? "—")
                                .font(.system(size: 13, weight: .medium))
                                .foregroundStyle(Theme.ink)
                        }
                        Spacer()
                        Text("-\(rule.points ?? 0) 分")
                            .font(.system(size: 13, weight: .bold))
                            .foregroundStyle(Theme.red)
                    }
                    .padding(12)
                    if rule.id != rules.last?.id {
                        Divider().padding(.leading, 12)
                    }
                }
            }
            .card(padding: 4)
        }
    }

    private var logsSection: some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(title: "信用记录")
            if logs.isEmpty {
                EmptyStateView(icon: "list.bullet", title: "暂无记录")
                    .card()
            } else {
                VStack(spacing: 8) {
                    ForEach(logs.prefix(20)) { log in
                        HStack {
                            VStack(alignment: .leading, spacing: 3) {
                                Text(log.reason ?? log.typeLabel ?? "—")
                                    .font(.system(size: 13, weight: .medium))
                                    .foregroundStyle(Theme.ink)
                                Text(DateText.short(log.createTime))
                                    .font(.system(size: 10))
                                    .foregroundStyle(Theme.sub)
                            }
                            Spacer()
                            Text(changeText(log.changeAmount))
                                .font(.system(size: 14, weight: .bold, design: .rounded))
                                .foregroundStyle((log.changeAmount ?? 0) >= 0 ? Theme.green : Theme.red)
                            Text("\(log.beforeScore ?? 0)→\(log.afterScore ?? 0)")
                                .font(.system(size: 10, design: .monospaced))
                                .foregroundStyle(Theme.sub)
                        }
                        .card(padding: 12)
                    }
                }
            }
        }
    }

    private func durationText(_ sec: Int?) -> String {
        let s = sec ?? 0
        return String(format: "%02d:%02d", s / 60, s % 60)
    }

    private func changeText(_ amount: Int?) -> String {
        let v = amount ?? 0
        return v >= 0 ? "+\(v)" : "\(v)"
    }

    private func reload() async {
        do {
            async let i = APIClient.shared.creditInfo()
            async let l = APIClient.shared.creditLogs()
            async let r = APIClient.shared.creditRules()
            async let v = APIClient.shared.learningVideos()
            info = try await i
            logs = try await l
            rules = try await r
            videos = try await v
            if let s = info?.score { app.creditScore = s }
        } catch {
            app.showToast(error.localizedDescription)
        }
    }
}