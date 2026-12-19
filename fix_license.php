<?php
// This file contains the corrected license output section for admin_data
// Copy the lines below and replace the corresponding section in license-server/api.php

            'activations' => (int)($lic['activations'] ?? 0),
            'released_from' => (string)($lic['released_from'] ?? ''),
            'released_at' => (int)($lic['released_at'] ?? 0),
            'user_limit' => (int)($lic['user_limit'] ?? 0),
            'auto_renew' => !empty($lic['auto_renew']),
            'install' => $inst,
        ];