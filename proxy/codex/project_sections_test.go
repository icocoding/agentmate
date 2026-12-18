package codex

import "testing"

func TestDesktopProjectSectionsUseActiveOwnerAndCatalog(t *testing.T) {
	data := []byte(`{
	  "electron-renderer-content-owner": "current",
	  "app-server-project-id-by-legacy-project-id-by-host": {
	    "local": {"legacy": "migrated"}
	  },
	  "electron-owner-atoms:current": {
	    "sidebar-custom-sections-v3": {
	      "workspace": {"sections": [
	        {"name":"Daily","itemKeys":["codex:project:local","codex:project:never-authorized","codex:thread:thread"]},
	        {"name":"Projects","itemKeys":["codex:project:legacy"]},
	        {"name":"Remote","hostSectionIds":{"remote":"abc"},"itemKeys":["codex:project:ungrouped"]}
	      ]}
	    }
	  },
	  "electron-owner-atoms:previous": {
	    "sidebar-custom-sections-v3": {
	      "workspace": {"sections":[{"name":"Previous owner","itemKeys":["codex:project:ungrouped"]}]}
	    }
	  }
	}`)
	got := desktopProjectSections(data, []DesktopProject{{ID: "local"}, {ID: "migrated"}, {ID: "ungrouped"}})
	if len(got) != 2 || got["local"] != "Daily" || got["migrated"] != "Projects" {
		t.Fatalf("desktop groups = %#v", got)
	}
}

func TestDesktopProjectSectionsReadSQLiteSettingsRows(t *testing.T) {
	rows := []byte(`[
	  {"scope":"global","key":"electron-renderer-content-owner","value":"\"next\""},
	  {"scope":"electron-owner-atoms:previous","key":"sidebar-custom-sections-v3","value":"{\"a\":{\"sections\":[{\"name\":\"Old\",\"itemKeys\":[\"codex:project:p1\"]}]}}"},
	  {"scope":"electron-owner-atoms:next","key":"sidebar-custom-sections-v3","value":"{\"b\":{\"sections\":[{\"name\":\"Stock\",\"hostSectionIds\":{\"local\":\"s1\"},\"itemKeys\":[\"codex:project:p1\"]}]}}"}
	]`)
	data, ok := desktopStateRows(rows)
	if !ok {
		t.Fatal("rows rejected")
	}
	got := desktopProjectSections(data, []DesktopProject{{ID: "p1"}})
	if got["p1"] != "Stock" {
		t.Fatalf("desktop groups = %#v", got)
	}
	if _, ok := desktopStateRows([]byte("")); !ok {
		t.Fatal("empty settings should yield an empty state")
	}
}
