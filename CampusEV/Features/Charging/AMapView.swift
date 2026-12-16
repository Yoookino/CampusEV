import SwiftUI
import WebKit

struct AMapStationMarker: Identifiable, Equatable {
    let id: Int
    let name: String
    let longitude: Double
    let latitude: Double
}

struct AMapView: UIViewRepresentable {
    let centerLat: Double
    let centerLon: Double
    let stations: [AMapStationMarker]
    var onSelectStation: (Int) -> Void

    func makeCoordinator() -> Coordinator {
        Coordinator(onSelectStation: onSelectStation)
    }

    func makeUIView(context: Context) -> WKWebView {
        let config = WKWebViewConfiguration()
        config.userContentController.add(context.coordinator, name: "mapBridge")
        let webView = WKWebView(frame: .zero, configuration: config)
        webView.isOpaque = false
        webView.backgroundColor = .clear
        webView.scrollView.isScrollEnabled = false
        webView.autoresizingMask = [.flexibleWidth, .flexibleHeight]
        webView.navigationDelegate = context.coordinator
        context.coordinator.webView = webView
        context.coordinator.isPageLoaded = false
        webView.loadHTMLString(Self.statusHTML("地图加载中"), baseURL: nil)
        context.coordinator.loadMapConfig()
        return webView
    }

    func updateUIView(_ webView: WKWebView, context: Context) {
        context.coordinator.onSelectStation = onSelectStation
        context.coordinator.centerLat = centerLat
        context.coordinator.centerLon = centerLon
        context.coordinator.stations = stations
        context.coordinator.applyMapUpdateIfReady()
    }

    fileprivate static func updateMarkersScript(centerLon: Double, centerLat: Double, stations: [AMapStationMarker]) -> String {
        let payload = stations.map {
            "{id:\($0.id),name:\"\(escape($0.name))\",lng:\($0.longitude),lat:\($0.latitude)}"
        }.joined(separator: ",")
        return "if(window.updateMarkers){updateMarkers(\(centerLon),\(centerLat),[\(payload)]);}"
    }

    private static func escape(_ s: String) -> String {
        s.replacingOccurrences(of: "\\", with: "\\\\")
            .replacingOccurrences(of: "\"", with: "\\\"")
    }

    private static func escapeJS(_ s: String) -> String {
        escape(s)
            .replacingOccurrences(of: "'", with: "\\'")
            .replacingOccurrences(of: "\n", with: "")
            .replacingOccurrences(of: "\r", with: "")
    }

    private static func escapeHTML(_ s: String) -> String {
        s.replacingOccurrences(of: "&", with: "&amp;")
            .replacingOccurrences(of: "<", with: "&lt;")
            .replacingOccurrences(of: ">", with: "&gt;")
    }

    fileprivate static func statusHTML(_ message: String) -> String {
        """
        <!DOCTYPE html><html><head>
        <meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no"/>
        <style>html,body{margin:0;padding:0;width:100%;height:100%;background:#E7F8EF;color:#0B3B2E;font:14px -apple-system,sans-serif;display:flex;align-items:center;justify-content:center;}</style>
        </head><body>\(escapeHTML(message))</body></html>
        """
    }

    fileprivate static func baseHTML(jsKey: String, securityJsCode: String) -> String {
        let key = escapeJS(jsKey)
        let security = escapeJS(securityJsCode)
        return """
    <!DOCTYPE html><html><head>
    <meta name="viewport" content="width=device-width,initial-scale=1,maximum-scale=1,user-scalable=no"/>
    <style>html,body{margin:0;padding:0;width:100%;height:100%;}#map{margin:0;padding:0;width:100%;height:100%;min-height:200px;background:#E7F8EF;}</style>
    <script>window._AMapSecurityConfig={securityJsCode:'\(security)'};</script>
    <script src="https://webapi.amap.com/maps?v=2.0&key=\(key)"></script>
    </head><body>
    <div id="map"></div>
    <script>
    var map, markers=[];
    window._pendingMarkers=null;
    function init(){
      if(map){return;}
      map=new AMap.Map('map',{zoom:15,center:[119.447887,26.005046],viewMode:'2D'});
      setTimeout(function(){ if(map&&map.resize){map.resize();} }, 0);
    }
    function boot(){
      if(typeof AMap==='undefined'){ setTimeout(boot,50); return; }
      init();
      if(window._pendingMarkers){
        var p=window._pendingMarkers;
        window._pendingMarkers=null;
        updateMarkers(p[0],p[1],p[2]);
      }
    }
    window.addEventListener('load',function(){ boot(); });
    window.updateMarkers=function(lng,lat,list){
      if(typeof AMap==='undefined'||!map){
        window._pendingMarkers=[lng,lat,list||[]];
        if(typeof AMap!=='undefined'){init();}
        else{setTimeout(boot,50);}
        if(!map){return;}
      }
      map.setZoomAndCenter(15,[lng,lat]);
      markers.forEach(function(m){map.remove(m);});
      markers=[];
      (list||[]).forEach(function(s){
        var m=new AMap.Marker({
          position:[s.lng,s.lat],
          title:s.name,
          label:{content:s.name,direction:'top'}
        });
        m.on('click',function(){
          if(window.webkit&&window.webkit.messageHandlers&&window.webkit.messageHandlers.mapBridge){
            window.webkit.messageHandlers.mapBridge.postMessage({type:'station',id:s.id});
          }
        });
        map.add(m);
        markers.push(m);
      });
      setTimeout(function(){ if(map&&map.resize){map.resize();} }, 0);
    };
    </script>
    </body></html>
    """
    }
}

extension AMapView {
    final class Coordinator: NSObject, WKScriptMessageHandler, WKNavigationDelegate {
        var onSelectStation: (Int) -> Void
        weak var webView: WKWebView?
        var isPageLoaded = false
        var centerLat: Double = 26.005046
        var centerLon: Double = 119.447887
        var stations: [AMapStationMarker] = []

        init(onSelectStation: @escaping (Int) -> Void) {
            self.onSelectStation = onSelectStation
        }

        func loadMapConfig() {
            Task { @MainActor in
                guard let webView else { return }
                do {
                    let secrets = try await APIClient.shared.amapConfig()
                    isPageLoaded = false
                    webView.loadHTMLString(
                        AMapView.baseHTML(jsKey: secrets.jsKey, securityJsCode: secrets.securityJsCode),
                        baseURL: nil
                    )
                } catch {
                    isPageLoaded = false
                    webView.loadHTMLString(AMapView.statusHTML("地图暂不可用"), baseURL: nil)
                }
            }
        }

        func applyMapUpdateIfReady() {
            guard isPageLoaded, let webView else { return }
            let script = AMapView.updateMarkersScript(
                centerLon: centerLon,
                centerLat: centerLat,
                stations: stations
            )
            webView.evaluateJavaScript(script, completionHandler: nil)
        }

        func webView(_ webView: WKWebView, didFinish navigation: WKNavigation!) {
            isPageLoaded = true
            applyMapUpdateIfReady()
        }

        func userContentController(_ userContentController: WKUserContentController, didReceive message: WKScriptMessage) {
            guard message.name == "mapBridge",
                  let body = message.body as? [String: Any],
                  body["type"] as? String == "station",
                  let id = body["id"] as? Int else { return }
            onSelectStation(id)
        }
    }
}