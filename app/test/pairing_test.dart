import 'package:flutter_test/flutter_test.dart';
import 'package:vpnhub/pairing.dart';
import 'package:vpnhub/screens/sites.dart';

void main() {
  test('codes and links from the panel', () {
    const invitation = (url: 'https://hub.example.com', code: 'ABCD2345');
    expect(parseInvitation('https://hub.example.com/pair#ABCD2345'), invitation);
    expect(parseInvitation(' https://hub.example.com/pair/#ABCD2345\n'), invitation);
    expect(parseInvitation('vpnhub://pair?url=https%3A%2F%2Fhub.example.com&code=ABCD2345'), invitation);
    expect(parseInvitation('https://example.com:8443/panel/pair#A')?.url, 'https://example.com:8443/panel');
  });

  test('anything else is not an invitation', () {
    for (final text in [
      '', 'hello', 'https://hub.example.com', 'https://hub.example.com/pair', 'https://hub.example.com/login#A', //
      'vpnhub://pair?code=A',
      'vpnhub://pair?url=https%3A%2F%2Fhub.example.com',
      'vpnhub://other?url=https://a.b&code=A',
      'ftp://hub.example.com/pair#A', 'vpnhub://pair?url=javascript:alert(1)&code=A', 'WIFI:S:home;T:WPA;P:x;;',
    ]) {
      expect(parseInvitation(text), isNull, reason: text);
    }
  });

  test('addresses as people type them', () {
    expect(hubAddresses(' Hub.Example.com '), ['https://hub.example.com']);
    expect(hubAddresses('hub.example.com:8443'), ['https://hub.example.com:8443']);
    expect(hubAddresses('https://example.com/vpn/devices?x=1#y'), [
      'https://example.com', 'https://example.com/vpn', 'https://example.com/vpn/devices', //
    ]);
    for (final bad in ['', 'hub', 'two words', 'https://user:pass@example.com', 'ftp://example.com']) {
      expect(hubAddresses(bad), isEmpty, reason: bad);
    }
  });

  test('files with sites: Amnezia, our own and broken ones', () {
    expect(SitesScreen.parseFile('[{"hostname": "a.ru", "ip": "1.2.3.4"}, {"ip": "x"}, "b.ru", 5]'), ['a.ru', 'b.ru']);
    expect(SitesScreen.parseFile('a.ru\n# comment\nb.ru # bank\n'), ['a.ru', '', 'b.ru']);
    expect(SitesScreen.parseFile('[{"hostname": '), hasLength(1));
  });
}
