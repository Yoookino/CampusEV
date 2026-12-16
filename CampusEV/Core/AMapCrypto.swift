import CryptoKit
import Foundation

struct AMapCipherPayload: Decodable {
    let alg: String?
    let nonce: String?
    let ciphertext: String?
}

struct AMapSecrets: Decodable, Equatable {
    let jsKey: String
    let securityJsCode: String
}

enum AMapCrypto {
    static func open(_ payload: AMapCipherPayload, token: String) throws -> AMapSecrets {
        guard payload.alg == nil || payload.alg == "AES-256-GCM",
              let nonceText = payload.nonce,
              let cipherText = payload.ciphertext,
              let nonceData = Data(base64Encoded: nonceText),
              let sealed = Data(base64Encoded: cipherText),
              sealed.count > 16 else {
            throw APIError.decoding
        }
        let keyData = SHA256.hash(data: Data("CampusEV-AMap-v1|\(token)".utf8))
        let key = SymmetricKey(data: Data(keyData))
        let tag = sealed.suffix(16)
        let ciphertext = sealed.dropLast(16)
        do {
            let box = try AES.GCM.SealedBox(
                nonce: AES.GCM.Nonce(data: nonceData),
                ciphertext: ciphertext,
                tag: tag
            )
            let plain = try AES.GCM.open(box, using: key)
            let secrets = try JSONDecoder().decode(AMapSecrets.self, from: plain)
            guard !secrets.jsKey.isEmpty, !secrets.securityJsCode.isEmpty else {
                throw APIError.server("地图配置不完整")
            }
            return secrets
        } catch let error as APIError {
            throw error
        } catch {
            throw APIError.decoding
        }
    }
}
