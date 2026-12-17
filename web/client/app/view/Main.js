Ext.define('LivePersonalTool.view.Main', {
  extend: 'Ext.container.Viewport',
  alias: 'widget.lpt-main',
  layout: 'border',

  initComponent: function () {
    var me = this;
    me.listeners = {
      afterrender: function () {
        me.syncResponsiveLayout(Ext.Element.getViewportWidth());
      },
      resize: function (viewport, width) {
        me.syncResponsiveLayout(width);
      }
    };
    me.items = [{
      region: 'north',
      xtype: 'toolbar',
      height: 58,
      items: [
        { xtype: 'image', src: '/resources/icon.png', width: 40, height: 40 },
        { xtype: 'component', html: '<b>Live Personal Tool</b>', width: 230, style: 'font-size: 18px; line-height: 40px; color: #23384a;' },
        { xtype: 'tbfill' },
        {
          text: 'Google Drive Sync',
          iconCls: 'x-fa fa-sync',
          handler: function () { me.setPage('sync'); }
        },
        {
          text: 'Profile',
          iconCls: 'x-fa fa-user',
          handler: function () { me.setPage('profile'); }
        }
      ]
    }, {
      region: 'west',
      itemId: 'navigation',
      width: 280,
      split: false,
      collapsible: true,
      collapsed: Ext.Element.getViewportWidth() <= 720,
      title: 'Workspace',
      cls: 'lpt-nav',
      items: [{
        xtype: 'container',
        itemId: 'navigationButtons',
        padding: 10,
        defaults: {
          xtype: 'button',
          ui: 'plain-toolbar',
          width: '100%',
          margin: '3 0',
          scale: 'medium',
          toggleGroup: 'lpt-nav',
          enableToggle: true,
          allowDepress: false,
          iconAlign: 'left',
          textAlign: 'left',
          handler: function (button) { me.setPage(button.pageKey); }
        },
        items: [
          { text: 'Overview', iconCls: 'x-fa fa-home', pageKey: 'dashboard', pressed: true },
          { text: 'Fit Track', iconCls: 'x-fa fa-heartbeat', pageKey: 'fit' },
          { text: 'Vehicle Maintenance', iconCls: 'x-fa fa-wrench', pageKey: 'vehicle' },
          { text: 'Credit Loan Monitor', iconCls: 'x-fa fa-credit-card', pageKey: 'loan' },
          { text: 'Profile Settings', iconCls: 'x-fa fa-user', pageKey: 'profile' },
          { text: 'Backup & Restore', iconCls: 'x-fa fa-database', pageKey: 'backup' },
          { text: 'Sync & Conflicts', iconCls: 'x-fa fa-sync', pageKey: 'sync' }
        ]
      }]
    }, {
      region: 'center',
      xtype: 'container',
      itemId: 'pageHost',
      cls: 'lpt-content',
      layout: 'card',
      items: [
        { xtype: 'lpt-dashboard', itemId: 'dashboard' },
        { xtype: 'lpt-fit', itemId: 'fit' },
        { xtype: 'lpt-vehicle', itemId: 'vehicle' },
        { xtype: 'lpt-loan', itemId: 'loan' },
        { xtype: 'lpt-profile', itemId: 'profile' },
        { xtype: 'lpt-backup', itemId: 'backup' },
        { xtype: 'lpt-sync', itemId: 'sync' }
      ]
    }];
    me.callParent();
    me.setPage('dashboard');
  },

  setPage: function (key) {
    var host = this.down('#pageHost');
    var page = host.down('#' + key);
    if (page) {
      this.down('#navigationButtons').items.each(function (button) {
        button.setPressed(button.pageKey === key);
      });
      host.setActiveItem(page);
      if (page.refreshData) {
        page.refreshData();
      }
    }
  },

  syncResponsiveLayout: function (width) {
    this.syncNavigationWidth(width);
    var dashboard = this.down('#dashboard');
    if (dashboard && dashboard.syncResponsiveLayout) {
      dashboard.syncResponsiveLayout(width);
    }
  },

  syncNavigationWidth: function (width) {
    var navigation = this.down('#navigation');
    if (!navigation) {
      return;
    }

    if (width <= 720 && !navigation.collapsed) {
      navigation.collapse();
    } else if (width > 720 && navigation.collapsed) {
      navigation.expand();
    }
  }
});
