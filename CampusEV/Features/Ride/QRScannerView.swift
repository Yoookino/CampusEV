import AVFoundation
import SwiftUI
import UIKit

struct QRScannerView: View {
    var onCode: (String) -> Void
    var onUnavailable: ((String) -> Void)?

    @State private var cameraState: CameraState = .checking

    private enum CameraState {
        case checking
        case ready
        case unavailable(String)
    }

    var body: some View {
        ZStack {
            switch cameraState {
            case .checking:
                ProgressView("正在打开相机")
                    .tint(.white)
                    .foregroundStyle(.white)
            case .ready:
                QRCaptureRepresentable(onCode: onCode, onUnavailable: { message in
                    cameraState = .unavailable(message)
                    onUnavailable?(message)
                })
                scannerOverlay
            case .unavailable(let message):
                VStack(spacing: 8) {
                    Image(systemName: "camera.fill")
                        .font(.system(size: 22, weight: .semibold))
                    Text(message)
                        .font(.system(size: 12, weight: .medium))
                        .multilineTextAlignment(.center)
                }
                .foregroundStyle(.white)
                .padding(16)
            }
        }
        .frame(maxWidth: .infinity)
        .frame(height: 220)
        .background(Color.black.opacity(0.88))
        .clipShape(RoundedRectangle(cornerRadius: 18, style: .continuous))
        .task { await prepareCamera() }
    }

    private var scannerOverlay: some View {
        RoundedRectangle(cornerRadius: 16, style: .continuous)
            .stroke(Theme.lime, lineWidth: 2)
            .frame(width: 148, height: 148)
            .overlay(alignment: .bottom) {
                Text("对准车辆二维码")
                    .font(.system(size: 11, weight: .semibold))
                    .foregroundStyle(.white)
                    .padding(.horizontal, 10)
                    .padding(.vertical, 4)
                    .background(.black.opacity(0.45))
                    .clipShape(Capsule())
                    .offset(y: 28)
            }
    }

    private func prepareCamera() async {
        guard UIImagePickerController.isSourceTypeAvailable(.camera) || AVCaptureDevice.default(for: .video) != nil else {
            cameraState = .unavailable("当前设备没有可用相机，请从下方列表选车")
            onUnavailable?("当前设备没有可用相机，请从下方列表选车")
            return
        }
        switch AVCaptureDevice.authorizationStatus(for: .video) {
        case .authorized:
            cameraState = .ready
        case .notDetermined:
            let granted = await AVCaptureDevice.requestAccess(for: .video)
            cameraState = granted ? .ready : .unavailable("未获得相机权限，请从下方列表选车")
            if !granted {
                onUnavailable?("未获得相机权限，请从下方列表选车")
            }
        default:
            cameraState = .unavailable("相机权限未开启，请从下方列表选车")
            onUnavailable?("相机权限未开启，请从下方列表选车")
        }
    }
}

private struct QRCaptureRepresentable: UIViewControllerRepresentable {
    var onCode: (String) -> Void
    var onUnavailable: (String) -> Void

    func makeUIViewController(context: Context) -> QRCaptureController {
        let controller = QRCaptureController()
        controller.onCode = onCode
        controller.onUnavailable = onUnavailable
        return controller
    }

    func updateUIViewController(_ uiViewController: QRCaptureController, context: Context) {
        uiViewController.onCode = onCode
        uiViewController.onUnavailable = onUnavailable
    }
}

final class QRCaptureController: UIViewController, AVCaptureMetadataOutputObjectsDelegate {
    var onCode: ((String) -> Void)?
    var onUnavailable: ((String) -> Void)?

    private let session = AVCaptureSession()
    private var preview: AVCaptureVideoPreviewLayer?
    private var lastCode: String?
    private var lastScanAt = Date.distantPast

    override func viewDidLoad() {
        super.viewDidLoad()
        view.backgroundColor = .black
        configureSession()
    }

    override func viewDidLayoutSubviews() {
        super.viewDidLayoutSubviews()
        preview?.frame = view.bounds
    }

    override func viewWillAppear(_ animated: Bool) {
        super.viewWillAppear(animated)
        startSession()
    }

    override func viewWillDisappear(_ animated: Bool) {
        super.viewWillDisappear(animated)
        stopSession()
    }

    private func configureSession() {
        session.beginConfiguration()
        session.sessionPreset = .high
        guard let device = AVCaptureDevice.default(for: .video),
              let input = try? AVCaptureDeviceInput(device: device),
              session.canAddInput(input) else {
            session.commitConfiguration()
            onUnavailable?("无法打开相机，请从下方列表选车")
            return
        }
        session.addInput(input)

        let output = AVCaptureMetadataOutput()
        guard session.canAddOutput(output) else {
            session.commitConfiguration()
            onUnavailable?("相机不支持扫码，请从下方列表选车")
            return
        }
        session.addOutput(output)
        output.setMetadataObjectsDelegate(self, queue: DispatchQueue.main)
        if output.availableMetadataObjectTypes.contains(.qr) {
            output.metadataObjectTypes = [.qr]
        }
        session.commitConfiguration()

        let layer = AVCaptureVideoPreviewLayer(session: session)
        layer.videoGravity = .resizeAspectFill
        view.layer.addSublayer(layer)
        preview = layer
    }

    private func startSession() {
        guard !session.isRunning else { return }
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            self?.session.startRunning()
        }
    }

    private func stopSession() {
        guard session.isRunning else { return }
        DispatchQueue.global(qos: .userInitiated).async { [weak self] in
            self?.session.stopRunning()
        }
    }

    func metadataOutput(
        _ output: AVCaptureMetadataOutput,
        didOutput metadataObjects: [AVMetadataObject],
        from connection: AVCaptureConnection
    ) {
        guard let object = metadataObjects.first as? AVMetadataMachineReadableCodeObject,
              object.type == .qr,
              let value = object.stringValue?.trimmingCharacters(in: .whitespacesAndNewlines),
              !value.isEmpty else { return }
        let now = Date()
        if value == lastCode, now.timeIntervalSince(lastScanAt) < 2 {
            return
        }
        lastCode = value
        lastScanAt = now
        onCode?(value)
    }
}
