FROM jenkins/jenkins:lts-jdk21

RUN jenkins-plugin-cli --plugins workflow-aggregator kubernetes git credentials-binding

COPY init-configure.groovy /usr/share/jenkins/ref/init.groovy.d/01-configure.groovy

USER jenkins
