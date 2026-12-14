Ext.define('LivePersonalTool.view.Profile', {
  extend: 'Ext.panel.Panel',
  alias: 'widget.lpt-profile',
  title: 'Profile Settings',
  border: false,
  scrollable: true,
  bodyStyle: 'background:transparent',

  initComponent: function () {
    var me = this;
    me.items = [{
      xtype: 'container',
      margin: '10 0 0 0',
      padding: '4 0 14 15',
      items: [{ xtype: 'component', html: '<div class="lpt-page-title">Profile Settings</div><div class="lpt-subtitle">Your personal details are stored locally and included in data sync.</div>' }]
    }, {
      xtype: 'form',
      itemId: 'profileForm',
      cls: 'lpt-card',
      bodyPadding: 20,
      width: 720,
      defaults: { anchor: '100%', labelWidth: 140 },
      items: [
        { xtype: 'textfield', name: 'fullName', fieldLabel: 'Full name', allowBlank: false },
        { xtype: 'datefield', name: 'dateOfBirth', fieldLabel: 'Date of birth', format: 'Y-m-d', submitFormat: 'Y-m-d' },
        { xtype: 'textfield', name: 'address', fieldLabel: 'Address' },
        { xtype: 'textfield', name: 'email', fieldLabel: 'Email', vtype: 'email' },
        {
          xtype: 'container', layout: { type: 'hbox', align: 'middle' }, margin: '8 0 12',
          items: [
            { xtype: 'component', itemId: 'photoPreview', width: 90, height: 90, cls: 'lpt-photo-preview', html: '<div class="lpt-photo-placeholder">No photo</div>' },
            { xtype: 'filefield', name: 'photo', itemId: 'photoField', fieldLabel: 'Profile photo', labelWidth: 115, buttonText: 'Choose image', margin: '0 0 0 16', width: 420, accept: 'image/*', listeners: { change: function (field) { me.uploadPhoto(field); } } }
          ]
        }
      ],
      buttons: [{
        text: 'Save profile', cls: 'lpt-primary-button',
        handler: function () {
          var form = me.down('#profileForm');
          if (!form.getForm().isValid()) { return; }
          var values = form.getForm().getValues();
          if (!values.dateOfBirth) { delete values.dateOfBirth; }
          Api.saveJSON('/profile', values, function () { me.refreshData(); }, 'PUT');
        }
      }]
    }];
    me.callParent();
  },

  refreshData: function () {
    var me = this;
    Api.request({
      url: '/profile',
      success: function (profile) {
        var form = me.down('#profileForm');
        form.getForm().setValues(profile);
        if (profile.dateOfBirth) {
          form.down('[name=dateOfBirth]').setValue(Ext.Date.parse(profile.dateOfBirth, 'Y-m-d'));
        }
        me.setPhoto(profile.photoPath);
      }
    });
  },

  uploadPhoto: function (field) {
    var me = this;
    var file = field.fileInputEl.dom.files && field.fileInputEl.dom.files[0];
    if (!file) { return; }
    var body = new FormData();
    body.append('photo', file);
    fetch('/api/v1/profile/photo', {
      method: 'POST',
      headers: { 'X-Client-ID': Api.getClientID() },
      body: body
    }).then(function (response) {
      return response.json().then(function (data) {
        if (!response.ok) { throw new Error(data.error || 'Photo upload failed'); }
        return data;
      });
    }).then(function (data) {
      me.setPhoto(data.photoPath);
      Api.toast('Profile photo updated.');
    }).catch(function (error) {
      Ext.Msg.alert('Photo upload failed', Ext.String.htmlEncode(error.message));
    });
  },

  setPhoto: function (path) {
    var preview = this.down('#photoPreview');
    if (path) {
      preview.update('<img class="lpt-profile-photo" src="' + Ext.String.htmlEncode(path) + '" alt="Profile photo">');
    } else {
      preview.update('<div class="lpt-photo-placeholder">No photo</div>');
    }
  }
});
