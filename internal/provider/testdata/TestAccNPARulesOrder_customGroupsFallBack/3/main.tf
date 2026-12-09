variable "name" {
  type = string
}

resource "netskope_npa_policy_groups" "g1" {
  group_name = "${var.name}-group-1"

  group_order = {
    group_id = "2"
    order    = "after"
  }
}

resource "netskope_npa_policy_groups" "g2" {
  group_name = "${var.name}-group-2"

  group_order = {
    group_id = netskope_npa_policy_groups.g1.id
    order    = "after"
  }
}

resource "netskope_npa_publisher" "test" {
  publisher_name = "${var.name}-publisher"
}

resource "netskope_npa_private_app" "test" {
  private_app_name     = "${var.name}-app"
  private_app_hostname = "192.168.1.100"

  protocols = [
    {
      port     = "443"
      protocol = "tcp"
    }
  ]

  publishers = [
    {
      publisher_id   = tostring(netskope_npa_publisher.test.publisher_id)
      publisher_name = netskope_npa_publisher.test.publisher_name
    }
  ]

  use_publisher_dns       = true
  trust_self_signed_certs = false
}

resource "netskope_npa_rules" "rule_a0" {
  rule_name = "${var.name}-rule-a0"
  enabled   = "1"
  group_id  = netskope_npa_policy_groups.g1.id

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_a1" {
  rule_name = "${var.name}-rule-a1"
  enabled   = "1"
  group_id  = netskope_npa_policy_groups.g1.id

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_a2" {
  rule_name = "${var.name}-rule-a2"
  enabled   = "1"
  group_id  = netskope_npa_policy_groups.g1.id

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_b0" {
  rule_name = "${var.name}-rule-b0"
  enabled   = "1"
  group_id  = netskope_npa_policy_groups.g2.id

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

resource "netskope_npa_rules" "rule_b1" {
  rule_name = "${var.name}-rule-b1"
  enabled   = "1"
  group_id  = netskope_npa_policy_groups.g2.id

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

# A_NEW is new: created at the bottom, then inserted after A0.

resource "netskope_npa_rules" "rule_a_new" {
  rule_name = "${var.name}-rule-a-new"
  enabled   = "1"
  group_id  = netskope_npa_policy_groups.g1.id

  rule_data = {
    policy_type           = "private-app"
    match_criteria_action = { action_name = "allow" }
    private_apps          = [netskope_npa_private_app.test.private_app_name]
    access_method         = ["Client"]
  }

  rule_order = { order = "bottom" }

  lifecycle {
    ignore_changes = [rule_order]
  }
}

# Order: A0, A_NEW, A1, A2 (group 1), B0, B1 (group 2)
resource "netskope_npa_rules_order" "test" {
  rule_ids = [
    netskope_npa_rules.rule_a0.id,
    netskope_npa_rules.rule_a_new.id,
    netskope_npa_rules.rule_a1.id,
    netskope_npa_rules.rule_a2.id,
    netskope_npa_rules.rule_b0.id,
    netskope_npa_rules.rule_b1.id,
  ]
}
