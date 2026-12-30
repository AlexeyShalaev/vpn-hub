import 'dart:ui';

import 'native.dart';

/// 'system', 'ru' or 'en', as chosen in the settings.
String chosenLanguage = 'system';

String get language {
  if (chosenLanguage != 'system') return chosenLanguage;
  return PlatformDispatcher.instance.locale.languageCode == 'ru' ? 'ru' : 'en';
}

/// Both texts stand next to each other in the code, so neither can be forgotten.
String tr(String ru, String en) => language == 'ru' ? ru : en;

/// The same for texts about the device, written for a phone. The Russian words change alike.
String trDevice(String ru, String en) => onComputer
    ? tr(ru.replaceAll('телефон', 'компьютер').replaceAll('Телефон', 'Компьютер'), en.replaceAll('phone', 'computer'))
    : onTv
    ? tr(
        ru.replaceAll('телефон', 'телевизор').replaceAll('Телефон', 'Телевизор'),
        en.replaceAll('phone', 'TV').replaceAll('Tap ', 'Press '),
      )
    : tr(ru, en);

/// "3 сервера": [one] for 1, [few] for 2-4, [many] for the rest.
String count(int n, (String, String, String) ru, (String, String) en) {
  if (language != 'ru') return '$n ${n == 1 ? en.$1 : en.$2}';
  final tens = n % 100, units = n % 10;
  if (tens >= 11 && tens <= 14) return '$n ${ru.$3}';
  if (units == 1) return '$n ${ru.$1}';
  return units >= 2 && units <= 4 ? '$n ${ru.$2}' : '$n ${ru.$3}';
}

String bytes(num n) {
  const ru = ['Б', 'КБ', 'МБ', 'ГБ', 'ТБ'], en = ['B', 'KB', 'MB', 'GB', 'TB'];
  var i = 0;
  while (n >= 1024 && i < 4) {
    n /= 1024;
    i++;
  }
  final text = i == 0 || n >= 100 ? n.round().toString() : n.toStringAsFixed(1);
  return language == 'ru' ? '${text.replaceAll('.', ',')} ${ru[i]}' : '$text ${en[i]}';
}

/// "15:40", or "3:40 PM" where the clock of the device says so.
String clock(DateTime time) {
  final minutes = time.minute.toString().padLeft(2, '0');
  if (language == 'ru' || PlatformDispatcher.instance.alwaysUse24HourFormat) return '${time.hour}:$minutes';
  return '${(time.hour + 11) % 12 + 1}:$minutes ${time.hour < 12 ? 'AM' : 'PM'}';
}

/// "3 февраля", with the year when it is another one.
String dateText(DateTime time) {
  const ru = [
    'января',
    'февраля',
    'марта',
    'апреля',
    'мая',
    'июня',
    'июля',
    'августа',
    'сентября',
    'октября',
    'ноября',
    'декабря',
  ];
  const en = [
    'January',
    'February',
    'March',
    'April',
    'May',
    'June',
    'July',
    'August',
    'September',
    'October',
    'November',
    'December',
  ];
  final year = time.year == DateTime.now().year ? '' : ' ${time.year}';
  return language == 'ru' ? '${time.day} ${ru[time.month - 1]}$year' : '${time.day} ${en[time.month - 1]}$year';
}

String ago(DateTime time) {
  final d = DateTime.now().difference(time);
  if (d.inMinutes < 1) return tr('только что', 'just now');
  if (d.inHours < 1) {
    return '${count(d.inMinutes, ('минуту', 'минуты', 'минут'), ('minute', 'minutes'))} ${tr('назад', 'ago')}';
  }
  if (d.inDays < 1) {
    return '${count(d.inHours, ('час', 'часа', 'часов'), ('hour', 'hours'))} ${tr('назад', 'ago')}';
  }
  return '${count(d.inDays, ('день', 'дня', 'дней'), ('day', 'days'))} ${tr('назад', 'ago')}';
}
