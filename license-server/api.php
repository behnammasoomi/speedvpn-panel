<?php
/**
 * SpeedVPN License Server (single-file PHP API, PHP 7.4+)
 *
 * Deploy to e.g. https://your-site/license/api.php
 * Data is stored in ./data/store.php (protected, never served as plain text).
 *
 * Client (panel) actions:
 *   POST ?action=heartbeat   {install_id, license_key, reactivate, panel_url, hostname, version, user_count}
 * Public:
 *   GET/POST ?action=ping
 * Admin actions (POST JSON, Authorization: Bearer <admin token> for all except admin_login):
 *   admin_login {password} -> {token, expires_at}
 *   admin_data
 *   admin_create_licenses {months, lifetime, count, note}
 *   admin_license_action {id, action: enable|disable|release|extend|note|delete, months?, note?}
 *   admin_install_action {install_id, action: block|unblock|delete|set_limit, limit?}
 *   admin_save_settings {telegram, whatsapp, contact_id, trial_limit}
 *   admin_change_password {current_password, new_password} -> {token, expires_at}
 */
declare(strict_types=1);

error_reporting(0);
ini_set('display_errors', '0');
date_default_timezone_set('UTC');

define('SV_DATA_DIR', __DIR__ . '/data');
define('SV_STORE', SV_DATA_DIR . '/store.php');
define('SV_STORE_PREFIX', "<?php http_response_code(404); exit; __halt_compiler(); ");
define('SV_TOKEN_TTL', 12 * 3600);

function sv_out($data, int $code = 200): void
{
    http_response_code($code);
    header('Content-Type: application/json; charset=utf-8');
    header('Cache-Control: no-store');
    header('X-Content-Type-Options: nosniff');
    echo json_encode($data, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
    exit;
}

function sv_fail(string $error, int $code = 400, array $extra = []): void
{
    sv_out(array_merge(['ok' => false, 'error' => $error], $extra), $code);
}

function sv_now(): int
{
    return time();
}

function sv_body(): array
{
    $raw = file_get_contents('php://input');
    if ($raw === false || trim($raw) === '') {
        return [];
    }
    $data = json_decode($raw, true);
    return is_array($data) ? $data : [];
}

function sv_client_ip(): string
{
    $ip = (string)($_SERVER['REMOTE_ADDR'] ?? '');
    return substr($ip, 0, 64);
}

function sv_clean_str($v, int $max): string
{
    $s = is_string($v) ? $v : (is_numeric($v) ? (string)$v : '');
    $s = trim(preg_replace('/[\x00-\x1F\x7F]+/', ' ', $s));
    if (function_exists('mb_substr')) {
        return mb_substr($s, 0, $max, 'UTF-8');
    }
    return substr($s, 0, $max);
}

function sv_client_headers(): array
{
    if (function_exists('getallheaders')) {
        $h = getallheaders();
        if (is_array($h)) {
            return $h;
        }
    }
    return [];
}

// ---------- storage ----------

function sv_default_store(): array
{
    return [
        'version' => 1,
        'created_at' => sv_now(),
        'settings' => [
            'admin_password_hash' => '',
            'telegram' => '',
            'whatsapp' => '',
            'contact_id' => '',
            'trial_limit' => 20,
        ],
        'next_license_id' => 1,
        'licenses' => [],
        'installs' => [],
        'tokens' => [],
        'events' => [],
    ];
}

function sv_bootstrap_password(): string
{
    $boot = __DIR__ . '/bootstrap.php';
    if (is_file($boot)) {
        $cfg = include $boot;
        if (is_array($cfg) && !empty($cfg['admin_password']) && is_string($cfg['admin_password'])) {
            return $cfg['admin_password'];
        }
    }
    return '';
}

function sv_ensure_store(): void
{
    if (is_file(SV_STORE)) {
        return;
    }
    if (!is_dir(SV_DATA_DIR)) {
        @mkdir(SV_DATA_DIR, 0700, true);
    }
    $pw = sv_bootstrap_password();
    if ($pw === '') {
        sv_fail('license server is not initialized (missing bootstrap password)', 500);
    }
    $store = sv_default_store();
    $store['settings']['admin_password_hash'] = password_hash($pw, PASSWORD_DEFAULT);
    $json = json_encode($store, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE | JSON_PRETTY_PRINT);
    $tmp = SV_STORE . '.tmp';
    if (@file_put_contents($tmp, SV_STORE_PREFIX . $json, LOCK_EX) === false || !@rename($tmp, SV_STORE)) {
        sv_fail('license server data directory is not writable', 500);
    }
    @chmod(SV_STORE, 0600);
    @unlink(__DIR__ . '/bootstrap.php');
    @unlink(__DIR__ . '/data/.htaccess');
    // Keep a deny rule for the data directory.
    @file_put_contents(SV_DATA_DIR . '/.htaccess', "<IfModule mod_authz_core.c>\nRequire all denied\n</IfModule>\n<IfModule !mod_authz_core.c>\nDeny from all\n</IfModule>\n");
}

function sv_decode(string $raw): array
{
    $json = substr($raw, strlen(SV_STORE_PREFIX));
    $data = json_decode($json, true);
    if (!is_array($data)) {
        throw new RuntimeException('license store is corrupted');
    }
    return $data;
}

function sv_read_store(): array
{
    sv_ensure_store();
    $fp = @fopen(SV_STORE, 'rb');
    if (!$fp) {
        sv_fail('cannot read license store', 500);
    }
    flock($fp, LOCK_SH);
    $raw = stream_get_contents($fp);
    flock($fp, LOCK_UN);
    fclose($fp);
    return sv_decode((string)$raw);
}

/**
 * Runs $fn(&$store, &$changed) under an exclusive lock and persists the store
 * when $changed is true. Returns whatever $fn returns.
 */
function sv_tx(callable $fn)
{
    sv_ensure_store();
    $fp = @fopen(SV_STORE, 'c+b');
    if (!$fp) {
        sv_fail('cannot open license store', 500);
    }
    if (!flock($fp, LOCK_EX)) {
        fclose($fp);
        sv_fail('cannot lock license store', 500);
    }
    $raw = stream_get_contents($fp);
    $store = strlen((string)$raw) > 0 ? sv_decode((string)$raw) : sv_default_store();
    $changed = false;
    try {
        $result = $fn($store, $changed);
        if ($changed) {
            $json = json_encode($store, JSON_UNESCAPED_SLASHES | JSON_UNESCAPED_UNICODE);
            ftruncate($fp, 0);
            rewind($fp);
            fwrite($fp, SV_STORE_PREFIX . $json);
            fflush($fp);
        }
        flock($fp, LOCK_UN);
        fclose($fp);
        return $result;
    } catch (Throwable $e) {
        flock($fp, LOCK_UN);
        fclose($fp);
        sv_fail('license store error: ' . $e->getMessage(), 500);
    }
}

function sv_event(array &$store, string $type, string $text, string $ip = ''): void
{
    $store['events'][] = ['at' => sv_now(), 'type' => $type, 'text' => $text, 'ip' => $ip];
    if (count($store['events']) > 500) {
        $store['events'] = array_slice($store['events'], -500);
    }
}

// ---------- helpers ----------

function sv_contact(array $store): array
{
    $s = $store['settings'];
    return [
        'telegram' => (string)($s['telegram'] ?? ''),
        'whatsapp' => (string)($s['whatsapp'] ?? ''),
        'contact_id' => (string)($s['contact_id'] ?? ''),
    ];
}

function sv_default_trial_limit(array $store): int
{
    $n = (int)($store['settings']['trial_limit'] ?? 20);
    return $n >= 1 && $n <= 100000 ? $n : 20;
}

function sv_install_trial_limit(array $store, array $ins): int
{
    $n = (int)($ins['trial_limit'] ?? 0);
    return $n > 0 ? $n : sv_default_trial_limit($store);
}

function sv_valid_install_id($v): string
{
    $s = is_string($v) ? trim($v) : '';
    return preg_match('/^[A-Za-z0-9_-]{8,64}$/', $s) ? $s : '';
}

function sv_norm_key($v): string
{
    $s = is_string($v) ? strtoupper(trim($v)) : '';
    $alnum = preg_replace('/[^A-Z0-9]/', '', $s);
    if (strlen($alnum) === 20 && strpos($alnum, 'SVPN') === 0) {
        return 'SVPN-' . substr($alnum, 4, 4) . '-' . substr($alnum, 8, 4) . '-' . substr($alnum, 12, 4) . '-' . substr($alnum, 16, 4);
    }
    return substr($s, 0, 40);
}

function sv_gen_key(array $store): string
{
    $alpha = 'ABCDEFGHJKLMNPQRSTUVWXYZ23456789';
    $existing = [];
    foreach ($store['licenses'] as $lic) {
        $existing[$lic['key']] = true;
    }
    for ($try = 0; $try < 50; $try++) {
        $parts = ['SVPN'];
        for ($g = 0; $g < 4; $g++) {
            $part = '';
            for ($i = 0; $i < 4; $i++) {
                $part .= $alpha[random_int(0, strlen($alpha) - 1)];
            }
            $parts[] = $part;
        }
        $key = implode('-', $parts);
        if (!isset($existing[$key])) {
            return $key;
        }
    }
    throw new RuntimeException('could not generate a unique license key');
}

function &sv_find_license_by_key(array &$store, string $key)
{
    $null = null;
    foreach ($store['licenses'] as $i => $lic) {
        if (($lic['key'] ?? '') === $key) {
            return $store['licenses'][$i];
        }
    }
    return $null;
}

function &sv_find_license_by_id(array &$store, int $id)
{
    $null = null;
    foreach ($store['licenses'] as $i => $lic) {
        if ((int)($lic['id'] ?? 0) === $id) {
            return $store['licenses'][$i];
        }
    }
    return $null;
}

function sv_license_state(array $lic, int $now): string
{
    if (empty($lic['enabled'])) {
        return 'disabled';
    }
    if ((string)($lic['bound_install_id'] ?? '') === '') {
        return 'unused';
    }
    $exp = (int)($lic['expires_at'] ?? 0);
    if (empty($lic['lifetime']) && $exp > 0 && $now >= $exp) {
        return 'expired';
    }
    return 'active';
}

function sv_add_months(int $base, int $months): int
{
    $dt = (new DateTimeImmutable('@' . $base))->setTimezone(new DateTimeZone('UTC'));
    $mod = $dt->modify('+' . $months . ' months');
    if ($mod === false) {
        return $base + $months * 30 * 86400;
    }
    return $mod->getTimestamp();
}

function sv_admin_token(array $store): string
{
    // The token is accepted from "X-Admin-Token" (preferred, always reaches PHP
    // through CGI/LiteSpeed) and from "Authorization: Bearer ..." when present.
    $hdr = (string)($_SERVER['HTTP_X_ADMIN_TOKEN'] ?? '');
    if ($hdr === '') {
        $hdr = (string)($_SERVER['REDIRECT_HTTP_X_ADMIN_TOKEN'] ?? '');
    }
    if ($hdr === '') {
        $hdr = (string)($_SERVER['HTTP_AUTHORIZATION'] ?? '');
    }
    if ($hdr === '') {
        $hdr = (string)($_SERVER['REDIRECT_HTTP_AUTHORIZATION'] ?? '');
    }
    foreach (sv_client_headers() as $k => $v) {
        $lk = strtolower((string)$k);
        if ($lk === 'x-admin-token' || $lk === 'authorization') {
            $hdr = (string)$v;
            break;
        }
    }
    $tok = '';
    if (preg_match('/^Bearer\s+([a-f0-9]{32,128})$/i', trim($hdr), $m)) {
        $tok = strtolower($m[1]);
    } elseif (preg_match('/^[a-f0-9]{32,128}$/i', trim($hdr))) {
        $tok = strtolower(trim($hdr));
    }
    if ($tok === '') {
        return '';
    }
    $t = $store['tokens'][$tok] ?? null;
    if (!is_array($t) || (int)($t['expires_at'] ?? 0) <= sv_now()) {
        return '';
    }
    return $tok;
}

function sv_require_admin(array $store): string
{
    $tok = sv_admin_token($store);
    if ($tok === '') {
        sv_fail('unauthorized', 401);
    }
    return $tok;
}

function sv_issue_token(array &$store, bool $keepExisting = false): array
{
    $now = sv_now();
    foreach ($store['tokens'] as $tok => $meta) {
        if ((int)($meta['expires_at'] ?? 0) <= $now) {
            unset($store['tokens'][$tok]);
        }
    }
    if (!$keepExisting && count($store['tokens']) >= 20) {
        // Drop the oldest tokens.
        uasort($store['tokens'], function ($a, $b) {
            return ((int)($a['created_at'] ?? 0)) <=> ((int)($b['created_at'] ?? 0));
        });
        $store['tokens'] = array_slice($store['tokens'], -10, null, true);
    }
    $tok = bin2hex(random_bytes(24));
    $exp = $now + SV_TOKEN_TTL;
    $store['tokens'][$tok] = ['created_at' => $now, 'expires_at' => $exp];
    return ['token' => $tok, 'expires_at' => $exp];
}

function sv_valid_http_url(string $s): bool
{
    return $s === '' || (bool)preg_match('#^https?://[^\s<>"\']+$#i', $s);
}

// ---------- public actions ----------

function sv_heartbeat(array $in): void
{
    $installId = sv_valid_install_id($in['install_id'] ?? '');
    if ($installId === '') {
        sv_fail('invalid install id', 400);
    }
    $key = sv_norm_key($in['license_key'] ?? '');
    $reactivate = !empty($in['reactivate']);
    $panelUrl = sv_clean_str($in['panel_url'] ?? '', 200);
    if (!sv_valid_http_url($panelUrl)) {
        $panelUrl = '';
    }
    $hostname = sv_clean_str($in['hostname'] ?? '', 100);
    $version = sv_clean_str($in['version'] ?? '', 40);
    $userCount = max(0, (int)($in['user_count'] ?? 0));
    $ip = sv_client_ip();

    $resp = sv_tx(function (array &$store, bool &$changed) use ($installId, $key, $reactivate, $panelUrl, $hostname, $version, $userCount, $ip) {
        $now = sv_now();
        $changed = true;
        if (!isset($store['installs'][$installId]) || !is_array($store['installs'][$installId])) {
            $store['installs'][$installId] = [
                'install_id' => $installId,
                'panel_url' => '',
                'hostname' => '',
                'version' => '',
                'ip' => '',
                'user_count' => 0,
                'first_seen' => $now,
                'last_seen' => 0,
                'blocked' => false,
                'trial_limit' => 0,
                'last_status' => '',
                'license_key' => '',
                'first_ip' => $ip,
            ];
        }
        $ins = &$store['installs'][$installId];
        $ins['panel_url'] = $panelUrl;
        $ins['hostname'] = $hostname;
        $ins['version'] = $version;
        $ins['ip'] = $ip;
        $ins['user_count'] = $userCount;
        $ins['last_seen'] = $now;
        $base = [
            'ok' => true,
            'server_time' => $now,
            'contact' => sv_contact($store),
            'trial_limit' => sv_install_trial_limit($store, $ins),
        ];

        if ($key !== '') {
            $lic = &sv_find_license_by_key($store, $key);
            if ($lic === null) {
                $ins['last_status'] = 'invalid';
                $ins['license_key'] = '';
                unset($lic);
                return array_merge($base, ['ok' => false, 'status' => 'invalid', 'error' => 'license key not found']);
            }
            $licId = (int)$lic['id'];
            if (empty($lic['enabled'])) {
                $ins['last_status'] = 'disabled';
                $ins['license_key'] = $key;
                unset($lic);
                return array_merge($base, ['ok' => false, 'status' => 'disabled', 'error' => 'license is disabled']);
            }
            $bound = (string)($lic['bound_install_id'] ?? '');
            if ($bound !== '' && $bound !== $installId) {
                $ins['last_status'] = 'in_use';
                $ins['license_key'] = $key;
                $msg = 'license is already activated on another server';
                unset($lic);
                return array_merge($base, ['ok' => false, 'status' => 'in_use', 'error' => $msg]);
            }
            if ($bound === '' && (string)($lic['released_from'] ?? '') === $installId && !$reactivate) {
                $ins['last_status'] = 'released';
                $ins['license_key'] = '';
                unset($lic);
                return array_merge($base, ['ok' => false, 'status' => 'released', 'error' => 'license was released from this server; activate it again or use it on a new server']);
            }
            $exp = (int)($lic['expires_at'] ?? 0);
            if ($bound !== '' && empty($lic['lifetime']) && $exp > 0 && $now >= $exp) {
                $lic['last_check_at'] = $now;
                $ins['last_status'] = 'expired';
                $ins['license_key'] = $key;
                $out = array_merge($base, [
                    'ok' => false,
                    'status' => 'expired',
                    'error' => 'license has expired',
                    'license' => [
                        'months' => (int)$lic['months'],
                        'lifetime' => !empty($lic['lifetime']),
                        'expires_at' => $exp,
                        'activated_at' => (int)$lic['bound_at'],
                        'activated_ip' => (string)$lic['bound_ip'],
                    ],
                ]);
                unset($lic);
                return $out;
            }
            if ($bound === '') {
                // First activation (or re-activation on the same server).
                $lic['bound_install_id'] = $installId;
                $lic['bound_ip'] = $ip;
                $lic['bound_at'] = $now;
                $lic['expires_at'] = !empty($lic['lifetime']) ? 0 : sv_add_months($now, max(1, (int)$lic['months']));
                $lic['activations'] = (int)($lic['activations'] ?? 0) + 1;
                $lic['released_from'] = '';
                $lic['released_at'] = 0;
                $lic['last_ip'] = $ip;
                sv_event($store, 'license.activate', 'License ' . $lic['key'] . ' activated on ' . $ip . ($panelUrl !== '' ? ' (' . $panelUrl . ')' : ''), $ip);
            }
            $lic['last_check_at'] = $now;
            $lic['last_ip'] = $ip;
            $lic['panel_url'] = $panelUrl;
            $lic['hostname'] = $hostname;
            $ins['last_status'] = 'licensed';
            $ins['license_key'] = $key;
            $licOut = [
                'id' => $licId,
                'months' => (int)$lic['months'],
                'lifetime' => !empty($lic['lifetime']),
                'expires_at' => (int)$lic['expires_at'],
                'activated_at' => (int)$lic['bound_at'],
                'activated_ip' => (string)$lic['bound_ip'],
                'note' => (string)($lic['note'] ?? ''),
            ];
            unset($lic);
            return array_merge($base, ['ok' => true, 'status' => 'licensed', 'trial_limit' => 0, 'license' => $licOut]);
        }

        // No license key -> trial installation.
        $ins['license_key'] = '';
        if (!empty($ins['blocked'])) {
            $ins['last_status'] = 'blocked';
            $out = array_merge($base, ['ok' => false, 'status' => 'blocked', 'error' => 'this installation has been blocked by the administrator']);
            unset($ins);
            return $out;
        }
        $ins['last_status'] = 'trial';
        $out = array_merge($base, ['ok' => true, 'status' => 'trial']);
        unset($ins);
        return $out;
    });
    sv_out($resp);
}

// ---------- admin actions ----------

function sv_admin_login(): void
{
    $in = sv_body();
    $pw = is_string($in['password'] ?? null) ? $in['password'] : '';
    if ($pw === '') {
        sv_fail('password is required', 400);
    }
    $res = sv_tx(function (array &$store, bool &$changed) use ($pw) {
        $changed = true;
        $hash = (string)($store['settings']['admin_password_hash'] ?? '');
        if ($hash === '' || !password_verify($pw, $hash)) {
            usleep(350000);
            return ['ok' => false, 'error' => 'incorrect admin password'];
        }
        $tok = sv_issue_token($store);
        return array_merge(['ok' => true], $tok);
    });
    sv_out($res, !empty($res['ok']) ? 200 : 401);
}

function sv_admin_data(): void
{
    $store = sv_read_store();
    sv_require_admin($store);
    $now = sv_now();

    $licensesOut = [];
    $licByInstall = [];
    $stats = [
        'installs_total' => 0, 'installs_trial' => 0, 'installs_licensed' => 0, 'installs_online_24h' => 0,
        'licenses_total' => 0, 'licenses_active' => 0, 'licenses_unused' => 0, 'licenses_expired' => 0, 'licenses_disabled' => 0,
    ];
    foreach ($store['licenses'] as $lic) {
        $state = sv_license_state($lic, $now);
        $inst = null;
        $boundId = (string)($lic['bound_install_id'] ?? '');
        if ($boundId !== '' && isset($store['installs'][$boundId])) {
            $ins = $store['installs'][$boundId];
            $inst = [
                'install_id' => $boundId,
                'panel_url' => (string)($ins['panel_url'] ?? ''),
                'hostname' => (string)($ins['hostname'] ?? ''),
                'ip' => (string)($ins['ip'] ?? ''),
                'user_count' => (int)($ins['user_count'] ?? 0),
                'last_seen' => (int)($ins['last_seen'] ?? 0),
                'version' => (string)($ins['version'] ?? ''),
            ];
            $licByInstall[$boundId] = $lic;
        }
        $licOut = [
            'id' => (int)$lic['id'],
            'key' => (string)$lic['key'],
            'months' => (int)$lic['months'],
            'lifetime' => !empty($lic['lifetime']),
            'note' => (string)($lic['note'] ?? ''),
            'enabled' => !empty($lic['enabled']),
            'state' => $state,
            'created_at' => (int)$lic['created_at'],
            'bound_install_id' => $boundId,
            'bound_ip' => (string)($lic['bound_ip'] ?? ''),
            'bound_at' => (int)($lic['bound_at'] ?? 0),
            'expires_at' => (int)($lic['expires_at'] ?? 0),
            'last_check_at' => (int)($lic['last_check_at'] ?? 0),
            'activations' => (int)($lic['activations'] ?? 0),
            'released_from' => (string)($lic['released_from'] ?? ''),
            'released_at' => (int)($lic['released_at'] ?? 0),
            'user_limit' => (int)($lic['user_limit'] ?? 0),
            'auto_renew' => !empty($lic['auto_renew']),
            'install' => $inst,
        ];
        $licensesOut[] = $licOut;
        $stats['licenses_total']++;
        if ($state === 'active') {
            $stats['licenses_active']++;
        } elseif ($state === 'unused') {
            $stats['licenses_unused']++;
        } elseif ($state === 'expired') {
            $stats['licenses_expired']++;
        } elseif ($state === 'disabled') {
            $stats['licenses_disabled']++;
        }
    }

    $installsOut = [];
    foreach ($store['installs'] as $ins) {
        $iid = (string)($ins['install_id'] ?? '');
        $lic = $licByInstall[$iid] ?? null;
        $type = $lic !== null ? 'licensed' : 'trial';
        $installsOut[] = [
            'install_id' => $iid,
            'type' => $type,
            'panel_url' => (string)($ins['panel_url'] ?? ''),
            'hostname' => (string)($ins['hostname'] ?? ''),
            'version' => (string)($ins['version'] ?? ''),
            'ip' => (string)($ins['ip'] ?? ''),
            'user_count' => (int)($ins['user_count'] ?? 0),
            'first_seen' => (int)($ins['first_seen'] ?? 0),
            'last_seen' => (int)($ins['last_seen'] ?? 0),
            'blocked' => !empty($ins['blocked']),
            'trial_limit' => (int)($ins['trial_limit'] ?? 0),
            'effective_trial_limit' => sv_install_trial_limit($store, $ins),
            'last_status' => (string)($ins['last_status'] ?? ''),
            'license' => $lic !== null ? [
                'id' => (int)$lic['id'],
                'key' => (string)$lic['key'],
                'months' => (int)$lic['months'],
                'lifetime' => !empty($lic['lifetime']),
                'note' => (string)($lic['note'] ?? ''),
                'enabled' => !empty($lic['enabled']),
                'state' => sv_license_state($lic, $now),
                'expires_at' => (int)($lic['expires_at'] ?? 0),
                'bound_ip' => (string)($lic['bound_ip'] ?? ''),
                'user_limit' => (int)($lic['user_limit'] ?? 0),
            ] : null,
        ];
        $stats['installs_total']++;
        if ($type === 'licensed') {
            $stats['installs_licensed']++;
        } else {
            $stats['installs_trial']++;
        }
        if ($now - (int)($ins['last_seen'] ?? 0) <= 86400) {
            $stats['installs_online_24h']++;
        }
    }

    usort($licensesOut, function ($a, $b) { return $b['created_at'] <=> $a['created_at']; });
    usort($installsOut, function ($a, $b) { return $b['last_seen'] <=> $a['last_seen']; });
    $events = array_reverse($store['events'] ?? []);

    sv_out([
        'ok' => true,
        'server_time' => $now,
        'settings' => [
            'telegram' => (string)($store['settings']['telegram'] ?? ''),
            'whatsapp' => (string)($store['settings']['whatsapp'] ?? ''),
            'contact_id' => (string)($store['settings']['contact_id'] ?? ''),
            'trial_limit' => sv_default_trial_limit($store),
        ],
        'stats' => $stats,
        'installs' => $installsOut,
        'licenses' => $licensesOut,
        'events' => array_slice($events, 0, 100),
    ]);
}

function sv_admin_create_licenses(): void
{
    $in = sv_body();
    $lifetime = !empty($in['lifetime']);
    $months = (int)($in['months'] ?? 0);
    $count = (int)($in['count'] ?? 1);
    $note = sv_clean_str($in['note'] ?? '', 200);
    if (!$lifetime && ($months < 1 || $months > 12)) {
        sv_fail('months must be between 1 and 12 (or use lifetime)', 400);
    }
    if ($count < 1 || $count > 50) {
        sv_fail('count must be between 1 and 50', 400);
    }
    $keys = sv_tx(function (array &$store, bool &$changed) use ($lifetime, $months, $count, $note) {
        $tok = sv_require_admin($store);
        $changed = true;
        $now = sv_now();
        $keys = [];
        $ip = sv_client_ip();
        for ($i = 0; $i < $count; $i++) {
            $id = (int)($store['next_license_id'] ?? 1);
            $key = sv_gen_key($store);
            $store['licenses'][$id] = [
                'id' => $id,
                'key' => $key,
                'months' => $lifetime ? 0 : $months,
                'lifetime' => $lifetime,
                'note' => $note,
                'enabled' => true,
                'created_at' => $now,
                'bound_install_id' => '',
                'bound_ip' => '',
                'bound_at' => 0,
                'expires_at' => 0,
                'released_from' => '',
                'released_at' => 0,
                'last_check_at' => 0,
                'activations' => 0,
            ];
            $store['next_license_id'] = $id + 1;
            $keys[] = ['id' => $id, 'key' => $key];
        }
        sv_event($store, 'license.create', $count . ' ' . ($lifetime ? 'lifetime' : $months . '-month') . ' license(s) created', $ip);
        return ['ok' => true, 'keys' => $keys];
    });
    sv_out($keys);
}

function sv_admin_license_action(): void
{
    $in = sv_body();
    $id = (int)($in['id'] ?? 0);
    $action = sv_clean_str($in['action'] ?? '', 30);
    if ($id <= 0 || $action === '') {
        sv_fail('id and action are required', 400);
    }
    $res = sv_tx(function (array &$store, bool &$changed) use ($id, $action, $in) {
        sv_require_admin($store);
        $changed = true;
        $lic = &sv_find_license_by_id($store, $id);
        if ($lic === null) {
            return ['ok' => false, 'error' => 'license not found'];
        }
        $now = sv_now();
        $ip = sv_client_ip();
        $key = (string)$lic['key'];
        if ($action === 'enable') {
            $lic['enabled'] = true;
            sv_event($store, 'license.enable', 'License ' . $key . ' enabled', $ip);
        } elseif ($action === 'disable') {
            $lic['enabled'] = false;
            sv_event($store, 'license.disable', 'License ' . $key . ' disabled', $ip);
        } elseif ($action === 'release') {
            if ((string)($lic['bound_install_id'] ?? '') !== '') {
                $from = (string)$lic['bound_install_id'];
                $lic['released_from'] = $from;
                $lic['released_at'] = $now;
                $lic['bound_install_id'] = '';
                $lic['bound_ip'] = '';
                $lic['bound_at'] = 0;
                $lic['expires_at'] = 0;
                $lic['last_check_at'] = 0;
                sv_event($store, 'license.release', 'License ' . $key . ' released from ' . $from . '; it can now be activated on a new server', $ip);
            } else {
                $lic['released_from'] = '';
                $lic['released_at'] = 0;
                sv_event($store, 'license.release.cancel', 'Release lock cleared for ' . $key . ' (its previous server may activate it again)', $ip);
            }
        } elseif ($action === 'extend') {
            if (!empty($lic['lifetime'])) {
                $res = ['ok' => false, 'error' => 'a lifetime license never expires'];
                unset($lic);
                return $res;
            }
            $months = (int)($in['months'] ?? 0);
            if ($months < 1 || $months > 12) {
                unset($lic);
                return ['ok' => false, 'error' => 'months must be between 1 and 12'];
            }
            $bound = (string)($lic['bound_install_id'] ?? '') !== '';
            if ($bound) {
                $base = max($now, (int)($lic['expires_at'] ?? 0));
                $lic['expires_at'] = sv_add_months($base, $months);
            }
            $lic['months'] = max(0, (int)$lic['months']) + $months;
            sv_event($store, 'license.extend', 'License ' . $key . ' extended by ' . $months . ' month(s)', $ip);
        } elseif ($action === 'note') {
            $lic['note'] = sv_clean_str($in['note'] ?? '', 200);
            sv_event($store, 'license.note', 'Note updated for license ' . $key, $ip);
        } elseif ($action === 'delete') {
            // Leave any bound installation as a trial installation.
            foreach ($store['licenses'] as $idx => $item) {
                if ((int)($item['id'] ?? 0) === $id) {
                    unset($store['licenses'][$idx]);
                    break;
                }
            }
            sv_event($store, 'license.delete', 'License ' . $key . ' deleted', $ip);
        } else {
            unset($lic);
            return ['ok' => false, 'error' => 'unknown action'];
        }
        unset($lic);
        return ['ok' => true];
    });
    sv_out($res, !empty($res['ok']) ? 200 : 400);
}

function sv_admin_install_action(): void
{
    $in = sv_body();
    $iid = sv_valid_install_id($in['install_id'] ?? '');
    $action = sv_clean_str($in['action'] ?? '', 30);
    if ($iid === '' || $action === '') {
        sv_fail('install_id and action are required', 400);
    }
    $res = sv_tx(function (array &$store, bool &$changed) use ($iid, $action, $in) {
        sv_require_admin($store);
        $changed = true;
        if (!isset($store['installs'][$iid])) {
            return ['ok' => false, 'error' => 'installation not found'];
        }
        $now = sv_now();
        $ip = sv_client_ip();
        if ($action === 'block') {
            $store['installs'][$iid]['blocked'] = true;
            sv_event($store, 'install.block', 'Installation ' . $iid . ' blocked', $ip);
        } elseif ($action === 'unblock') {
            $store['installs'][$iid]['blocked'] = false;
            sv_event($store, 'install.unblock', 'Installation ' . $iid . ' unblocked', $ip);
        } elseif ($action === 'set_limit') {
            $limit = (int)($in['limit'] ?? 0);
            if ($limit < 0 || $limit > 100000) {
                return ['ok' => false, 'error' => 'invalid trial limit'];
            }
            $store['installs'][$iid]['trial_limit'] = $limit;
            sv_event($store, 'install.limit', 'Installation ' . $iid . ' trial limit set to ' . ($limit > 0 ? $limit : 'default'), $ip);
        } elseif ($action === 'delete') {
            // Free any license bound to this installation.
            foreach ($store['licenses'] as $lid => $lic) {
                if ((string)($lic['bound_install_id'] ?? '') === $iid) {
                    $store['licenses'][$lid]['bound_install_id'] = '';
                    $store['licenses'][$lid]['bound_ip'] = '';
                    $store['licenses'][$lid]['bound_at'] = 0;
                    $store['licenses'][$lid]['expires_at'] = 0;
                    $store['licenses'][$lid]['last_check_at'] = 0;
                    $store['licenses'][$lid]['released_from'] = '';
                    $store['licenses'][$lid]['released_at'] = 0;
                    sv_event($store, 'license.release', 'License ' . $lic['key'] . ' freed because installation ' . $iid . ' was deleted', $ip);
                }
            }
            unset($store['installs'][$iid]);
            sv_event($store, 'install.delete', 'Installation ' . $iid . ' deleted', $ip);
        } else {
            return ['ok' => false, 'error' => 'unknown action'];
        }
        return ['ok' => true];
    });
    sv_out($res, !empty($res['ok']) ? 200 : 400);
}

function sv_admin_save_settings(): void
{
    $in = sv_body();
    $telegram = sv_clean_str($in['telegram'] ?? '', 300);
    $whatsapp = sv_clean_str($in['whatsapp'] ?? '', 300);
    $contactId = sv_clean_str($in['contact_id'] ?? '', 300);
    $trialLimit = (int)($in['trial_limit'] ?? 20);
    if ($trialLimit < 1 || $trialLimit > 100000) {
        sv_fail('trial limit must be between 1 and 100000', 400);
    }
    if ($telegram !== '' && !sv_valid_contact_value($telegram)) {
        sv_fail('invalid Telegram address', 400);
    }
    if ($whatsapp !== '' && !sv_valid_contact_value($whatsapp)) {
        sv_fail('invalid WhatsApp address', 400);
    }
    $res = sv_tx(function (array &$store, bool &$changed) use ($telegram, $whatsapp, $contactId, $trialLimit) {
        sv_require_admin($store);
        $changed = true;
        $store['settings']['telegram'] = $telegram;
        $store['settings']['whatsapp'] = $whatsapp;
        $store['settings']['contact_id'] = $contactId;
        $store['settings']['trial_limit'] = $trialLimit;
        sv_event($store, 'settings.save', 'Contact settings updated', sv_client_ip());
        return ['ok' => true, 'settings' => [
            'telegram' => $telegram, 'whatsapp' => $whatsapp, 'contact_id' => $contactId, 'trial_limit' => $trialLimit,
        ]];
    });
    sv_out($res, !empty($res['ok']) ? 200 : 400);
}

function sv_valid_contact_value(string $v): bool
{
    if (preg_match('/^https?:\/\/[^\s<>"\']+$/i', $v)) {
        return true;
    }
    if (preg_match('/^@?[A-Za-z0-9_.+\- ]{2,80}$/', $v)) {
        return true;
    }
    return false;
}

function sv_admin_change_password(): void
{
    $in = sv_body();
    $current = is_string($in['current_password'] ?? null) ? $in['current_password'] : '';
    $new = is_string($in['new_password'] ?? null) ? $in['new_password'] : '';
    if (strlen($new) < 8) {
        sv_fail('new password must be at least 8 characters', 400);
    }
    if (strlen($new) > 200) {
        sv_fail('new password is too long', 400);
    }
    $res = sv_tx(function (array &$store, bool &$changed) use ($current, $new) {
        sv_require_admin($store);
        $changed = true;
        $hash = (string)($store['settings']['admin_password_hash'] ?? '');
        if ($hash === '' || !password_verify($current, $hash)) {
            return ['ok' => false, 'error' => 'current admin password is incorrect'];
        }
        $store['settings']['admin_password_hash'] = password_hash($new, PASSWORD_DEFAULT);
        $store['tokens'] = [];
        $tok = sv_issue_token($store);
        sv_event($store, 'settings.password', 'License admin password changed', sv_client_ip());
        return array_merge(['ok' => true], $tok);
    });
    sv_out($res, !empty($res['ok']) ? 200 : 400);
}

// ---------- router ----------

try {
    if (($_SERVER['REQUEST_METHOD'] ?? 'GET') === 'OPTIONS') {
        http_response_code(204);
        exit;
    }
    $action = (string)($_GET['action'] ?? '');
    switch ($action) {
        case '':
        case 'ping':
            sv_out(['ok' => true, 'service' => 'SpeedVPN License Server', 'version' => '1.0', 'time' => sv_now()]);
            break;
        case 'heartbeat':
            sv_heartbeat(sv_body());
            break;
        case 'admin_login':
            sv_admin_login();
            break;
        case 'admin_data':
            sv_admin_data();
            break;
        case 'admin_create_licenses':
            sv_admin_create_licenses();
            break;
        case 'admin_license_action':
            sv_admin_license_action();
            break;
        case 'admin_install_action':
            sv_admin_install_action();
            break;
        case 'admin_save_settings':
            sv_admin_save_settings();
            break;
        case 'admin_change_password':
            sv_admin_change_password();
            break;
        default:
            sv_fail('unknown action', 404);
    }
} catch (Throwable $e) {
    sv_fail('server error: ' . $e->getMessage(), 500);
}
