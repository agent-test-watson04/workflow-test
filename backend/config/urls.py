from django.contrib import admin
from django.urls import include, path
from rest_framework_simplejwt.views import TokenObtainPairView, TokenRefreshView
from booking.views import MeView

urlpatterns = [
    path('admin/', admin.site.urls),
    path('api/v1/auth/token/', TokenObtainPairView.as_view(), name='token'),
    path('api/v1/auth/refresh/', TokenRefreshView.as_view(), name='refresh'),
    path('api/v1/me/', MeView.as_view(), name='me'),
    path('api/v1/', include('booking.urls')),
]
