// Decode every QR code in the PNG files given, with macOS's own detector (Core Image).
import CoreImage
import Foundation
let det = CIDetector(ofType: CIDetectorTypeQRCode, context: nil, options: [CIDetectorAccuracy: CIDetectorAccuracyHigh])!
for path in CommandLine.arguments.dropFirst() {
  guard let img = CIImage(contentsOf: URL(fileURLWithPath: path)) else { print("\(path)\tUNREADABLE"); continue }
  let found = det.features(in: img).compactMap { ($0 as? CIQRCodeFeature)?.messageString }
  print("\((path as NSString).lastPathComponent)\t\(found.isEmpty ? "NOTHING" : found.joined(separator: " | "))")
}
